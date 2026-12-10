package gmail

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"net/url"
	"slices"
	"strings"
	"time"

	"assistant/src/tools/workspace"
)

const defaultGmailAPIBase = "https://gmail.googleapis.com/gmail/v1"

// ErrHistoryExpired indicates the supplied Gmail historyId is no longer valid and must be re-seeded.
var ErrHistoryExpired = errors.New("gmail history id expired")

// GoogleMailFetcher implements MailFetcher and HistoryMailFetcher via the Gmail REST API.
type GoogleMailFetcher struct {
	client  *workspace.GoogleClient
	baseURL string
}

// NewGoogleMailFetcher creates a MailFetcher backed by GoogleClient.
func NewGoogleMailFetcher(client *workspace.GoogleClient) *GoogleMailFetcher {
	return &GoogleMailFetcher{client: client}
}

func (f *GoogleMailFetcher) apiBase() string {
	if strings.TrimSpace(f.baseURL) != "" {
		return strings.TrimRight(f.baseURL, "/")
	}
	return defaultGmailAPIBase
}

// CurrentHistoryID returns the mailbox's current Gmail historyId from /users/me/profile.
func (f *GoogleMailFetcher) CurrentHistoryID(ctx context.Context, account string) (string, error) {
	endpoint := fmt.Sprintf("%s/users/me/profile", f.apiBase())
	resp, err := f.client.DoAuthorizedRequest(ctx, account, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", fmt.Errorf("failed to query gmail profile for %s: %w", account, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("gmail profile endpoint returned status %d for %s", resp.StatusCode, account)
	}

	var profile struct {
		HistoryID string `json:"historyId"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&profile); err != nil {
		return "", fmt.Errorf("failed to decode gmail profile: %w", err)
	}
	if strings.TrimSpace(profile.HistoryID) == "" {
		return "", fmt.Errorf("gmail profile returned empty historyId for %s", account)
	}
	return profile.HistoryID, nil
}

// FetchHistoryAdded retrieves newly added unread INBOX emails since startHistoryID and returns the latest historyId.
func (f *GoogleMailFetcher) FetchHistoryAdded(ctx context.Context, account, startHistoryID string) ([]EmailSummary, string, error) {
	if strings.TrimSpace(startHistoryID) == "" {
		return nil, "", fmt.Errorf("startHistoryID is required")
	}

	var addedIDs []string
	seen := make(map[string]struct{})
	latestHistoryID := startHistoryID
	pageToken := ""

	for {
		page, err := f.fetchHistoryPage(ctx, account, startHistoryID, pageToken)
		if err != nil {
			return nil, "", err
		}
		if page.HistoryID != "" {
			latestHistoryID = page.HistoryID
		}
		addedIDs = appendNewUnreadIDs(addedIDs, seen, page.History)

		if page.NextPageToken == "" {
			break
		}
		pageToken = page.NextPageToken
	}

	if len(addedIDs) == 0 {
		return nil, latestHistoryID, nil
	}

	summaries := f.fetchMessageSummaries(ctx, account, addedIDs)
	return summaries, latestHistoryID, nil
}

type historyListPage struct {
	History       []historyRecord `json:"history"`
	NextPageToken string          `json:"nextPageToken"`
	HistoryID     string          `json:"historyId"`
}

type historyRecord struct {
	MessagesAdded []struct {
		Message struct {
			ID       string   `json:"id"`
			LabelIDs []string `json:"labelIds"`
		} `json:"message"`
	} `json:"messagesAdded"`
}

func (f *GoogleMailFetcher) fetchHistoryPage(ctx context.Context, account, startHistoryID, pageToken string) (*historyListPage, error) {
	params := url.Values{}
	params.Set("startHistoryId", startHistoryID)
	params.Set("historyTypes", "messageAdded")
	params.Set("labelId", "INBOX")
	if pageToken != "" {
		params.Set("pageToken", pageToken)
	}

	endpoint := fmt.Sprintf("%s/users/me/history?%s", f.apiBase(), params.Encode())
	resp, err := f.client.DoAuthorizedRequest(ctx, account, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to query gmail history for %s: %w", account, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrHistoryExpired
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("gmail history endpoint returned status %d for %s", resp.StatusCode, account)
	}

	var page historyListPage
	if err := json.NewDecoder(resp.Body).Decode(&page); err != nil {
		return nil, fmt.Errorf("failed to decode gmail history: %w", err)
	}
	return &page, nil
}

func appendNewUnreadIDs(dst []string, seen map[string]struct{}, records []historyRecord) []string {
	for _, rec := range records {
		for _, added := range rec.MessagesAdded {
			id := strings.TrimSpace(added.Message.ID)
			if id == "" || !isEligibleIncomingLabels(added.Message.LabelIDs) {
				continue
			}
			if _, exists := seen[id]; exists {
				continue
			}
			seen[id] = struct{}{}
			dst = append(dst, id)
		}
	}
	return dst
}

func isEligibleIncomingLabels(labels []string) bool {
	if slices.Contains(labels, "TRASH") || slices.Contains(labels, "SPAM") {
		return false
	}
	if len(labels) == 0 {
		return true
	}
	return slices.Contains(labels, "UNREAD")
}

// FetchUnread retrieves unread email summaries for the specified account.
func (f *GoogleMailFetcher) FetchUnread(ctx context.Context, account string, limit int) ([]EmailSummary, error) {
	if limit <= 0 {
		limit = 5
	}

	listURL := fmt.Sprintf("%s/users/me/messages?q=is:unread&maxResults=%d", f.apiBase(), limit)
	resp, err := f.client.DoAuthorizedRequest(ctx, account, http.MethodGet, listURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to query unread messages for %s: %w", account, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("gmail list endpoint returned status %d for %s", resp.StatusCode, account)
	}

	var listData struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&listData); err != nil {
		return nil, fmt.Errorf("failed to decode message list: %w", err)
	}

	if len(listData.Messages) == 0 {
		return nil, nil
	}

	ids := make([]string, 0, len(listData.Messages))
	for _, m := range listData.Messages {
		ids = append(ids, m.ID)
	}
	return f.fetchMessageSummaries(ctx, account, ids), nil
}

func (f *GoogleMailFetcher) fetchMessageSummaries(ctx context.Context, account string, ids []string) []EmailSummary {
	summaries := make([]EmailSummary, 0, len(ids))
	for _, id := range ids {
		if summary, err := f.fetchSingleMessage(ctx, account, id); err == nil {
			summaries = append(summaries, summary)
		}
	}
	return summaries
}

func (f *GoogleMailFetcher) fetchSingleMessage(ctx context.Context, account, messageID string) (EmailSummary, error) {
	endpoint := fmt.Sprintf(
		"%s/users/me/messages/%s?format=metadata&metadataHeaders=From&metadataHeaders=To&metadataHeaders=Subject&metadataHeaders=Date",
		f.apiBase(),
		url.PathEscape(messageID),
	)

	resp, err := f.client.DoAuthorizedRequest(ctx, account, http.MethodGet, endpoint, nil)
	if err != nil {
		return EmailSummary{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return EmailSummary{}, fmt.Errorf("message metadata returned %d", resp.StatusCode)
	}

	var item struct {
		ID       string `json:"id"`
		ThreadID string `json:"threadId"`
		Snippet  string `json:"snippet"`
		Payload  struct {
			Headers []struct {
				Name  string `json:"name"`
				Value string `json:"value"`
			} `json:"headers"`
		} `json:"payload"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&item); err != nil {
		return EmailSummary{}, err
	}

	summary := EmailSummary{
		ID:       item.ID,
		ThreadID: item.ThreadID,
		Account:  account,
		Snippet:  item.Snippet,
		Date:     time.Now().UTC(),
	}

	for _, h := range item.Payload.Headers {
		switch strings.ToLower(h.Name) {
		case "from":
			summary.From = h.Value
		case "to":
			summary.To = h.Value
		case "subject":
			summary.Subject = h.Value
		case "date":
			if t, err := mailParseDate(h.Value); err == nil {
				summary.Date = t
			}
		}
	}

	return summary, nil
}

func mailParseDate(raw string) (time.Time, error) {
	if t, err := mail.ParseDate(strings.TrimSpace(raw)); err == nil {
		return t, nil
	}
	formats := []string{
		time.RFC1123Z,
		time.RFC1123,
		time.RFC822Z,
		time.RFC822,
		"Mon, 2 Jan 2006 15:04:05 -0700",
		"2 Jan 2006 15:04:05 -0700",
	}
	for _, fmtStr := range formats {
		if t, err := time.Parse(fmtStr, raw); err == nil {
			return t, nil
		}
	}
	return time.Now().UTC(), nil
}
