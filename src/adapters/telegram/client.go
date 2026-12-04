package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// SentDocumentResult captures Telegram Bot API confirmation metadata for an uploaded document.
type SentDocumentResult struct {
	MessageID int    `json:"message_id"`
	FileID    string `json:"file_id,omitempty"`
	FileName  string `json:"file_name,omitempty"`
	FileSize  int64  `json:"file_size,omitempty"`
}

// BotClient abstracts Telegram Bot API operations for testability and decoupling.
type BotClient interface {
	SendMessage(ctx context.Context, chatID int64, text string) (int, error)
	SendMessageWithMarkup(ctx context.Context, chatID int64, text string, markup *InlineKeyboardMarkup) (int, error)
	EditMessageText(ctx context.Context, chatID int64, messageID int, text string) error
	EditMessageTextWithMarkup(ctx context.Context, chatID int64, messageID int, text string, markup *InlineKeyboardMarkup) error
	SendChatAction(ctx context.Context, chatID int64, action string) error
	SendDocument(ctx context.Context, chatID int64, filePath string, caption string) error
	SendDocumentWithConfirmation(ctx context.Context, chatID int64, filePath string, caption string) (*SentDocumentResult, error)
	GetUpdates(ctx context.Context, offset int, timeout int) ([]Update, error)
	AnswerCallbackQuery(ctx context.Context, callbackQueryID string, text string) error
	SetMyCommands(ctx context.Context, commands []BotCommand) error
}

// HTTPBotClient implements BotClient using direct HTTP calls to api.telegram.org.
type HTTPBotClient struct {
	token        string
	apiClient    *http.Client
	pollClient   *http.Client
	uploadClient *http.Client
	baseURL      string
}

// NewHTTPBotClient creates a real Telegram Bot client.
func NewHTTPBotClient(token string, httpClient *http.Client) *HTTPBotClient {
	var transport http.RoundTripper
	apiClient := httpClient
	if apiClient == nil {
		apiClient = &http.Client{Timeout: 15 * time.Second}
	} else {
		transport = apiClient.Transport
	}
	// Long-polling and file upload clients must not terminate prematurely before request completion
	pollClient := &http.Client{Timeout: 0, Transport: transport}
	uploadClient := &http.Client{Timeout: 0, Transport: transport}

	return &HTTPBotClient{
		token:        token,
		apiClient:    apiClient,
		pollClient:   pollClient,
		uploadClient: uploadClient,
		baseURL:      "https://api.telegram.org",
	}
}

// SetBaseURL overrides the API base URL (useful for testing or local Bot API servers).
func (c *HTTPBotClient) SetBaseURL(url string) {
	c.baseURL = url
}

// BaseURL returns the currently configured base URL.
func (c *HTTPBotClient) BaseURL() string {
	return c.baseURL
}

func detectParseMode(text string) ParseMode {
	if strings.Contains(text, "<") && strings.Contains(text, ">") {
		lower := strings.ToLower(text)
		if strings.Contains(lower, "<b>") || strings.Contains(lower, "<i>") ||
			strings.Contains(lower, "<code>") || strings.Contains(lower, "<pre>") ||
			strings.Contains(lower, "<blockquote>") || strings.Contains(lower, "<a href=") ||
			strings.Contains(lower, "<s>") || strings.Contains(lower, "<u>") ||
			strings.Contains(lower, "<tg-spoiler>") {
			return ParseModeHTML
		}
	}
	return ParseModeMarkdown
}

func (c *HTTPBotClient) SendMessage(ctx context.Context, chatID int64, text string) (int, error) {
	return c.SendMessageWithMarkup(ctx, chatID, text, nil)
}

func (c *HTTPBotClient) SendMessageWithMarkup(ctx context.Context, chatID int64, text string, markup *InlineKeyboardMarkup) (int, error) {
	mode := detectParseMode(text)
	payload := map[string]interface{}{
		"chat_id":    chatID,
		"text":       text,
		"parse_mode": string(mode),
	}
	if threadID := MessageThreadIDFromContext(ctx); threadID > 0 {
		payload["message_thread_id"] = threadID
	}
	if markup != nil {
		payload["reply_markup"] = markup
	}

	var res struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
		Result      struct {
			MessageID int `json:"message_id"`
		} `json:"result"`
	}

	err := c.postJSON(ctx, "sendMessage", payload, &res)
	if err == nil && res.OK {
		return res.Result.MessageID, nil
	}

	// Fallback: If markup/HTML parsing failed, retry as stripped raw plain text without parse_mode
	if isEntityParseError(err, res.Description) {
		delete(payload, "parse_mode")
		if mode == ParseModeHTML {
			payload["text"] = StripHTMLTags(text)
		}
		fallbackErr := c.postJSON(ctx, "sendMessage", payload, &res)
		if fallbackErr == nil && res.OK {
			return res.Result.MessageID, nil
		}
	}

	if err != nil {
		return 0, err
	}
	return 0, fmt.Errorf("telegram sendMessage error: %s", res.Description)
}

func (c *HTTPBotClient) EditMessageText(ctx context.Context, chatID int64, messageID int, text string) error {
	return c.EditMessageTextWithMarkup(ctx, chatID, messageID, text, nil)
}

func (c *HTTPBotClient) EditMessageTextWithMarkup(ctx context.Context, chatID int64, messageID int, text string, markup *InlineKeyboardMarkup) error {
	mode := detectParseMode(text)
	payload := map[string]interface{}{
		"chat_id":    chatID,
		"message_id": messageID,
		"text":       text,
		"parse_mode": string(mode),
	}
	if markup != nil {
		payload["reply_markup"] = markup
	}

	var res struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}

	err := c.postJSON(ctx, "editMessageText", payload, &res)
	if err == nil && res.OK {
		return nil
	}

	// If Telegram reports message is not modified, treat as success
	if strings.Contains(strings.ToLower(res.Description), "message is not modified") {
		return nil
	}

	// Fallback: If markup/HTML parsing failed, retry as stripped raw plain text without parse_mode
	if isEntityParseError(err, res.Description) {
		delete(payload, "parse_mode")
		if mode == ParseModeHTML {
			payload["text"] = StripHTMLTags(text)
		}
		fallbackErr := c.postJSON(ctx, "editMessageText", payload, &res)
		if fallbackErr == nil && res.OK {
			return nil
		}
		if strings.Contains(strings.ToLower(res.Description), "message is not modified") {
			return nil
		}
	}

	if err != nil {
		return err
	}
	return fmt.Errorf("telegram editMessageText error: %s", res.Description)
}

func (c *HTTPBotClient) SendChatAction(ctx context.Context, chatID int64, action string) error {
	payload := map[string]interface{}{
		"chat_id": chatID,
		"action":  action,
	}
	if threadID := MessageThreadIDFromContext(ctx); threadID > 0 {
		payload["message_thread_id"] = threadID
	}

	var res struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}

	if err := c.postJSON(ctx, "sendChatAction", payload, &res); err != nil {
		return err
	}
	if !res.OK {
		return fmt.Errorf("telegram sendChatAction error: %s", res.Description)
	}
	return nil
}

// SendDocument uploads and sends a file from disk to Telegram as a document.
func (c *HTTPBotClient) SendDocument(ctx context.Context, chatID int64, filePath string, caption string) error {
	_, err := c.SendDocumentWithConfirmation(ctx, chatID, filePath, caption)
	return err
}

// SendDocumentWithConfirmation uploads a file from disk to Telegram as a document using an exact
// Content-Length streaming body, handles 429 rate-limit retries, and returns Telegram's confirmed message metadata.
func (c *HTTPBotClient) SendDocumentWithConfirmation(ctx context.Context, chatID int64, filePath string, caption string) (*SentDocumentResult, error) {
	return c.sendMediaWithConfirmation(ctx, "sendDocument", "document", chatID, filePath, caption)
}

// SendAudioWithConfirmation uploads an audio file via Telegram sendAudio and returns message/file confirmation.
func (c *HTTPBotClient) SendAudioWithConfirmation(ctx context.Context, chatID int64, filePath string, caption string) (*SentDocumentResult, error) {
	return c.sendMediaWithConfirmation(ctx, "sendAudio", "audio", chatID, filePath, caption)
}

// SendVoiceWithConfirmation uploads a voice note (OGG/Opus) via Telegram sendVoice and returns confirmation.
func (c *HTTPBotClient) SendVoiceWithConfirmation(ctx context.Context, chatID int64, filePath string, caption string) (*SentDocumentResult, error) {
	return c.sendMediaWithConfirmation(ctx, "sendVoice", "voice", chatID, filePath, caption)
}

func (c *HTTPBotClient) sendMediaWithConfirmation(ctx context.Context, method, formField string, chatID int64, filePath, caption string) (*SentDocumentResult, error) {
	stat, err := os.Stat(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to stat %s %q: %w", formField, filePath, err)
	}
	if stat.IsDir() {
		return nil, fmt.Errorf("cannot send directory %q as %s", filePath, formField)
	}
	if stat.Size() == 0 {
		return nil, fmt.Errorf("cannot send empty (0-byte) file %q to Telegram", filePath)
	}

	const (
		cloudUploadLimit = 50 * 1024 * 1024
		localUploadLimit = 2000 * 1024 * 1024
	)
	isLocalServer := !strings.Contains(strings.ToLower(c.baseURL), "api.telegram.org")
	if isLocalServer && stat.Size() > localUploadLimit {
		return nil, fmt.Errorf("file size (%d bytes) exceeds local Telegram Bot API 2000MB limit", stat.Size())
	}
	if !isLocalServer && stat.Size() > cloudUploadLimit {
		return nil, fmt.Errorf("file size (%d bytes) exceeds Telegram Cloud Bot API 50MB limit", stat.Size())
	}

	safeCaption := truncateCaptionRunes(caption, 1024)
	url := fmt.Sprintf("%s/bot%s/%s", c.baseURL, c.token, method)

	const maxAttempts = 3
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}

		res, retryAfter, attemptErr := c.sendMediaOnce(ctx, url, method, formField, chatID, filePath, stat.Size(), safeCaption)
		if attemptErr == nil {
			return res, nil
		}
		if retryAfter > 0 && attempt < maxAttempts-1 {
			select {
			case <-time.After(retryAfter):
				continue
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		return nil, attemptErr
	}

	return nil, fmt.Errorf("%s failed after %d attempts", method, maxAttempts)
}

func (c *HTTPBotClient) sendMediaOnce(
	ctx context.Context,
	url string,
	method string,
	formField string,
	chatID int64,
	filePath string,
	fileSize int64,
	caption string,
) (*SentDocumentResult, time.Duration, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to open %s %q: %w", formField, filePath, err)
	}
	defer file.Close()

	var headerBuf bytes.Buffer
	bodyWriter := multipart.NewWriter(&headerBuf)
	if err := bodyWriter.WriteField("chat_id", strconv.FormatInt(chatID, 10)); err != nil {
		return nil, 0, fmt.Errorf("failed to write chat_id field: %w", err)
	}
	if threadID := MessageThreadIDFromContext(ctx); threadID > 0 {
		if err := bodyWriter.WriteField("message_thread_id", strconv.Itoa(threadID)); err != nil {
			return nil, 0, fmt.Errorf("failed to write message_thread_id field: %w", err)
		}
	}
	if caption != "" {
		if err := bodyWriter.WriteField("caption", caption); err != nil {
			return nil, 0, fmt.Errorf("failed to write caption field: %w", err)
		}
	}
	if _, err := bodyWriter.CreateFormFile(formField, filepath.Base(filePath)); err != nil {
		return nil, 0, fmt.Errorf("failed to create %s multipart header: %w", formField, err)
	}

	footerBytes := []byte("\r\n--" + bodyWriter.Boundary() + "--\r\n")
	totalLen := int64(headerBuf.Len()) + fileSize + int64(len(footerBytes))

	bodyReader := io.MultiReader(
		bytes.NewReader(headerBuf.Bytes()),
		file,
		bytes.NewReader(footerBytes),
	)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bodyReader)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to create %s request: %w", method, err)
	}
	req.ContentLength = totalLen
	req.Header.Set("Content-Type", bodyWriter.FormDataContentType())

	resp, err := c.uploadClient.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("%s request failed: %w", method, err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to read %s response: %w", method, err)
	}

	type mediaFileMeta struct {
		FileID   string `json:"file_id"`
		FileName string `json:"file_name"`
		FileSize int64  `json:"file_size"`
	}
	var res struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
		Parameters  struct {
			RetryAfter int `json:"retry_after"`
		} `json:"parameters"`
		Result struct {
			MessageID int           `json:"message_id"`
			Document  mediaFileMeta `json:"document"`
			Audio     mediaFileMeta `json:"audio"`
			Voice     mediaFileMeta `json:"voice"`
		} `json:"result"`
	}

	if err := json.Unmarshal(respBytes, &res); err != nil {
		return nil, 0, fmt.Errorf("failed to decode %s response (HTTP %d): %w", method, resp.StatusCode, err)
	}

	if resp.StatusCode == http.StatusTooManyRequests || (!res.OK && res.Parameters.RetryAfter > 0) {
		retrySec := res.Parameters.RetryAfter
		if retrySec <= 0 {
			retrySec = 2
		} else if retrySec > 15 {
			retrySec = 15
		}
		return nil, time.Duration(retrySec) * time.Second, fmt.Errorf("telegram %s rate limited: %s", method, res.Description)
	}

	if !res.OK {
		return nil, 0, fmt.Errorf("telegram %s error: %s", method, res.Description)
	}

	meta := res.Result.Document
	if formField == "audio" {
		meta = res.Result.Audio
	} else if formField == "voice" {
		meta = res.Result.Voice
	}

	return &SentDocumentResult{
		MessageID: res.Result.MessageID,
		FileID:    meta.FileID,
		FileName:  meta.FileName,
		FileSize:  meta.FileSize,
	}, 0, nil
}

func truncateCaptionRunes(s string, maxRunes int) string {
	if maxRunes <= 0 || len(s) <= maxRunes {
		return s
	}
	count := 0
	for idx := range s {
		if count == maxRunes-3 {
			return s[:idx] + "..."
		}
		count++
	}
	return s
}

func (c *HTTPBotClient) GetUpdates(ctx context.Context, offset int, timeout int) ([]Update, error) {
	url := fmt.Sprintf("%s/bot%s/getUpdates?offset=%d&timeout=%d", c.baseURL, c.token, offset, timeout)

	// Dynamically scale context timeout to avoid client cut-off before server responds
	pollCtx, cancel := context.WithTimeout(ctx, time.Duration(timeout+15)*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(pollCtx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create getUpdates request: %w", err)
	}

	resp, err := c.pollClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("getUpdates request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("getUpdates returned status %d", resp.StatusCode)
	}

	var res struct {
		OK          bool     `json:"ok"`
		Result      []Update `json:"result"`
		Description string   `json:"description"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return nil, fmt.Errorf("failed to decode getUpdates response: %w", err)
	}
	if !res.OK {
		return nil, fmt.Errorf("telegram getUpdates error: %s", res.Description)
	}

	return res.Result, nil
}

func (c *HTTPBotClient) AnswerCallbackQuery(ctx context.Context, callbackQueryID string, text string) error {
	payload := map[string]interface{}{
		"callback_query_id": callbackQueryID,
		"text":              text,
	}

	var res struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}

	if err := c.postJSON(ctx, "answerCallbackQuery", payload, &res); err != nil {
		return err
	}
	if !res.OK {
		return fmt.Errorf("telegram answerCallbackQuery error: %s", res.Description)
	}
	return nil
}

func (c *HTTPBotClient) SetMyCommands(ctx context.Context, commands []BotCommand) error {
	payload := map[string]interface{}{
		"commands": commands,
	}

	var res struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}

	if err := c.postJSON(ctx, "setMyCommands", payload, &res); err != nil {
		return err
	}
	if !res.OK {
		return fmt.Errorf("telegram setMyCommands error: %s", res.Description)
	}
	return nil
}

func (c *HTTPBotClient) postJSON(ctx context.Context, method string, payload interface{}, target interface{}) error {
	url := fmt.Sprintf("%s/bot%s/%s", c.baseURL, c.token, method)
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to serialize %s payload: %w", method, err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("failed to create %s request: %w", method, err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.apiClient.Do(req)
	if err != nil {
		return fmt.Errorf("%s network request failed: %w", method, err)
	}
	defer resp.Body.Close()

	// Handle 429 Too Many Requests backoff
	if resp.StatusCode == 429 {
		data, _ := io.ReadAll(resp.Body)
		var rateRes struct {
			Parameters struct {
				RetryAfter int `json:"retry_after"`
			} `json:"parameters"`
		}
		_ = json.Unmarshal(data, &rateRes)
		retrySec := rateRes.Parameters.RetryAfter
		if retrySec <= 0 || retrySec > 10 {
			retrySec = 2
		}
		select {
		case <-time.After(time.Duration(retrySec) * time.Second):
			// Retry once after backoff
			retryReq, retryErr := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
			if retryErr == nil {
				retryReq.Header.Set("Content-Type", "application/json")
				retryResp, doErr := c.apiClient.Do(retryReq)
				if doErr == nil {
					defer retryResp.Body.Close()
					return json.NewDecoder(retryResp.Body).Decode(target)
				}
			}
		case <-ctx.Done():
			return ctx.Err()
		}
		return fmt.Errorf("%s rate limited (429)", method)
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("failed to read %s response body: %w", method, err)
	}

	return json.Unmarshal(data, target)
}

func isEntityParseError(err error, description string) bool {
	desc := strings.ToLower(description)
	if strings.Contains(desc, "can't parse entities") ||
		strings.Contains(desc, "entity starting at byte offset") ||
		strings.Contains(desc, "unmatched") ||
		strings.Contains(desc, "bad request") {
		return true
	}
	if err != nil {
		errStr := strings.ToLower(err.Error())
		return strings.Contains(errStr, "can't parse entities") ||
			strings.Contains(errStr, "status 400")
	}
	return false
}

// MockSentDocument records a document upload via SendDocument.
type MockSentDocument struct {
	ChatID   int64
	FilePath string
	Caption  string
}

// MockBotClient records operations for unit testing.
type MockBotClient struct {
	mu                 sync.Mutex
	SentMessages       []string
	SentMarkups        []*InlineKeyboardMarkup
	SentThreadIDs      []int
	EditedTexts        []string
	ChatActions        []string
	SentDocuments      []MockSentDocument
	NextMsgID          int
	UpdatesQueue       []Update
	Callbacks          []string
	RegisteredCommands []BotCommand
	SendDocumentHook   func(ctx context.Context, chatID int64, filePath string, caption string) (*SentDocumentResult, error)
}

// NewMockBotClient creates an in-memory test double for unit testing.
func NewMockBotClient() *MockBotClient {
	return &MockBotClient{
		NextMsgID: 100,
	}
}

func (m *MockBotClient) SendMessage(ctx context.Context, chatID int64, text string) (int, error) {
	return m.SendMessageWithMarkup(ctx, chatID, text, nil)
}

func (m *MockBotClient) SendMessageWithMarkup(ctx context.Context, chatID int64, text string, markup *InlineKeyboardMarkup) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.NextMsgID++
	m.SentMessages = append(m.SentMessages, text)
	m.SentMarkups = append(m.SentMarkups, markup)
	m.SentThreadIDs = append(m.SentThreadIDs, MessageThreadIDFromContext(ctx))
	return m.NextMsgID, nil
}

func (m *MockBotClient) EditMessageText(ctx context.Context, chatID int64, messageID int, text string) error {
	return m.EditMessageTextWithMarkup(ctx, chatID, messageID, text, nil)
}

func (m *MockBotClient) EditMessageTextWithMarkup(ctx context.Context, chatID int64, messageID int, text string, markup *InlineKeyboardMarkup) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.EditedTexts = append(m.EditedTexts, text)
	return nil
}

func (m *MockBotClient) SendChatAction(ctx context.Context, chatID int64, action string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ChatActions = append(m.ChatActions, action)
	return nil
}

func (m *MockBotClient) SendDocument(ctx context.Context, chatID int64, filePath string, caption string) error {
	_, err := m.SendDocumentWithConfirmation(ctx, chatID, filePath, caption)
	return err
}

func (m *MockBotClient) SendDocumentWithConfirmation(ctx context.Context, chatID int64, filePath string, caption string) (*SentDocumentResult, error) {
	m.mu.Lock()
	hook := m.SendDocumentHook
	m.mu.Unlock()

	if hook != nil {
		res, err := hook(ctx, chatID, filePath, caption)
		if err != nil {
			return nil, err
		}
		m.mu.Lock()
		m.SentDocuments = append(m.SentDocuments, MockSentDocument{
			ChatID:   chatID,
			FilePath: filePath,
			Caption:  caption,
		})
		m.mu.Unlock()
		return res, nil
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	m.NextMsgID++
	msgID := m.NextMsgID
	m.SentDocuments = append(m.SentDocuments, MockSentDocument{
		ChatID:   chatID,
		FilePath: filePath,
		Caption:  caption,
	})
	return &SentDocumentResult{
		MessageID: msgID,
		FileID:    fmt.Sprintf("mock_file_%d", msgID),
		FileName:  filepath.Base(filePath),
	}, nil
}

func (m *MockBotClient) GetUpdates(ctx context.Context, offset int, timeout int) ([]Update, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.UpdatesQueue) == 0 {
		return nil, nil
	}
	updates := m.UpdatesQueue
	m.UpdatesQueue = nil
	return updates, nil
}

func (m *MockBotClient) AnswerCallbackQuery(ctx context.Context, callbackQueryID string, text string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Callbacks = append(m.Callbacks, fmt.Sprintf("%s:%s", callbackQueryID, text))
	return nil
}

func (m *MockBotClient) SetMyCommands(ctx context.Context, commands []BotCommand) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.RegisteredCommands = append([]BotCommand(nil), commands...)
	return nil
}

// QueueUpdates appends simulated updates for test retrieval.
func (m *MockBotClient) QueueUpdates(updates ...Update) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.UpdatesQueue = append(m.UpdatesQueue, updates...)
}

// GetSentMessages returns a thread-safe copy of all sent messages.
func (m *MockBotClient) GetSentMessages() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	copied := make([]string, len(m.SentMessages))
	copy(copied, m.SentMessages)
	return copied
}

// GetEditedTexts returns a thread-safe copy of all edited message texts.
func (m *MockBotClient) GetEditedTexts() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	copied := make([]string, len(m.EditedTexts))
	copy(copied, m.EditedTexts)
	return copied
}

// GetChatActions returns a thread-safe copy of all chat actions sent.
func (m *MockBotClient) GetChatActions() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	copied := make([]string, len(m.ChatActions))
	copy(copied, m.ChatActions)
	return copied
}

// GetSentDocuments returns a thread-safe copy of all documents sent.
func (m *MockBotClient) GetSentDocuments() []MockSentDocument {
	m.mu.Lock()
	defer m.mu.Unlock()
	copied := make([]MockSentDocument, len(m.SentDocuments))
	copy(copied, m.SentDocuments)
	return copied
}

// GetSentThreadIDs returns a thread-safe copy of message_thread_id values captured on sent messages.
func (m *MockBotClient) GetSentThreadIDs() []int {
	m.mu.Lock()
	defer m.mu.Unlock()
	copied := make([]int, len(m.SentThreadIDs))
	copy(copied, m.SentThreadIDs)
	return copied
}

// GetSentMarkups returns a thread-safe copy of inline keyboard markups attached to sent messages.
func (m *MockBotClient) GetSentMarkups() []*InlineKeyboardMarkup {
	m.mu.Lock()
	defer m.mu.Unlock()
	copied := make([]*InlineKeyboardMarkup, len(m.SentMarkups))
	copy(copied, m.SentMarkups)
	return copied
}

// ErrClientNil indicates that no BotClient implementation was provided.
var ErrClientNil = errors.New("telegram: bot client cannot be nil")
