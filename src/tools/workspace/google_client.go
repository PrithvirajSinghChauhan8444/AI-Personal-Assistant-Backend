package workspace

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type OAuthCredentials struct {
	Installed struct {
		ClientID     string `json:"client_id"`
		ClientSecret string `json:"client_secret"`
		TokenURI     string `json:"token_uri"`
	} `json:"installed"`
}

type OAuthToken struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	Expiry       time.Time `json:"expiry"`
	TokenType    string    `json:"token_type"`
}

type GoogleClient struct {
	mu              sync.RWMutex
	downloadIndexMu sync.Mutex
	configDir       string
	creds           *OAuthCredentials
	tokens          map[string]*OAuthToken
	client          *http.Client
	transferClient  *http.Client
	tokenInfoURL    string
	userInfoURL     string
	driveAPIBase    string
	driveUploadBase string
	classroomBase   string
	gmailAPIBase    string
	vaultDir        string
	downloadsBase   string
}

// VerifiedAccountInfo describes a verified Google account token found on disk.
type VerifiedAccountInfo struct {
	AccountKey string
	Email      string
	TokenPath  string
}

// AuthorizedRequestOptions configures optional headers, body sizing, and timeout profile for an authorized HTTP request.
type AuthorizedRequestOptions struct {
	Headers               map[string]string
	Body                  io.Reader
	ExplicitContentLength *int64
	LongTransfer          bool
}

func int64Ptr(v int64) *int64 {
	return &v
}

func NewGoogleClient(configDir string) *GoogleClient {
	if configDir == "" {
		configDir = "config"
	}
	return &GoogleClient{
		configDir:      configDir,
		tokens:         make(map[string]*OAuthToken),
		client:         &http.Client{Timeout: 30 * time.Second},
		transferClient: &http.Client{Timeout: 5 * time.Minute},
	}
}

func (gc *GoogleClient) driveBaseURL() string {
	if gc.driveAPIBase != "" {
		return strings.TrimRight(gc.driveAPIBase, "/")
	}
	return "https://www.googleapis.com/drive/v3"
}

func (gc *GoogleClient) driveUploadBaseURL() string {
	if gc.driveUploadBase != "" {
		return strings.TrimRight(gc.driveUploadBase, "/")
	}
	return "https://www.googleapis.com/upload/drive/v3"
}

func (gc *GoogleClient) classroomBaseURL() string {
	if gc.classroomBase != "" {
		return strings.TrimRight(gc.classroomBase, "/")
	}
	return "https://classroom.googleapis.com/v1"
}

func (gc *GoogleClient) gmailBaseURL() string {
	if gc.gmailAPIBase != "" {
		return strings.TrimRight(gc.gmailAPIBase, "/")
	}
	return "https://gmail.googleapis.com/gmail/v1"
}

func (gc *GoogleClient) GetAccessToken(ctx context.Context, account string) (string, error) {
	gc.mu.Lock()
	defer gc.mu.Unlock()

	accountKey := gc.resolveAccountKey(account)

	if tok, exists := gc.tokens[accountKey]; exists && tok != nil {
		if time.Until(tok.Expiry) > 2*time.Minute && tok.AccessToken != "" {
			return tok.AccessToken, nil
		}
	}

	tok, err := gc.loadTokenFromDisk(accountKey)
	if err != nil {
		return "", fmt.Errorf("failed to load token for account %q: %w", accountKey, err)
	}

	if time.Until(tok.Expiry) <= 2*time.Minute && tok.RefreshToken != "" {
		if err := gc.refreshToken(ctx, tok); err != nil {
			return "", fmt.Errorf("failed to refresh token for account %q: %w", accountKey, err)
		}
	}

	gc.tokens[accountKey] = tok
	return tok.AccessToken, nil
}

func (gc *GoogleClient) DoAuthorizedRequest(ctx context.Context, account, method, endpoint string, body io.Reader) (*http.Response, error) {
	headers := map[string]string{"Accept": "application/json"}
	if body != nil {
		headers["Content-Type"] = "application/json"
	}
	return gc.DoAuthorizedRawRequest(ctx, account, method, endpoint, AuthorizedRequestOptions{
		Headers: headers,
		Body:    body,
	})
}

// DoAuthorizedRawRequest executes an OAuth-authorized HTTP request with custom headers, optional Content-Length, and optional extended transfer timeout.
func (gc *GoogleClient) DoAuthorizedRawRequest(
	ctx context.Context,
	account, method, endpoint string,
	opts AuthorizedRequestOptions,
) (*http.Response, error) {
	token, err := gc.GetAccessToken(ctx, account)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, method, endpoint, opts.Body)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Authorization", "Bearer "+token)
	for k, v := range opts.Headers {
		req.Header.Set(k, v)
	}
	if opts.ExplicitContentLength != nil {
		req.ContentLength = *opts.ExplicitContentLength
	}

	httpClient := gc.client
	if opts.LongTransfer && gc.transferClient != nil {
		httpClient = gc.transferClient
	}
	return httpClient.Do(req)
}

// VerifyAccount checks whether an existing token for the requested account is present,
// valid (refreshing if needed), issued for this OAuth client, and matches the expected email.
func (gc *GoogleClient) VerifyAccount(ctx context.Context, account string) (*VerifiedAccountInfo, error) {
	rawAccount := strings.TrimSpace(strings.ToLower(account))
	expectedEmail := resolveExpectedEmail(rawAccount)

	gc.mu.Lock()
	defer gc.mu.Unlock()

	accountKey := gc.resolveAccountKey(rawAccount)
	tok, loadedPath, err := gc.loadTokenFromDiskWithPath(accountKey)
	if err != nil {
		return nil, fmt.Errorf("failed to load token for account %q: %w", accountKey, err)
	}

	refreshed, err := gc.ensureFreshTokenForVerify(ctx, accountKey, tok)
	if err != nil {
		return nil, err
	}

	expectedClientID := gc.expectedClientID()
	verifiedEmail, statusCode, err := gc.verifyTokenOnline(ctx, tok.AccessToken, expectedClientID)
	if err != nil {
		if !refreshed && tok.RefreshToken != "" && (statusCode == http.StatusBadRequest || statusCode == http.StatusUnauthorized) {
			if refreshErr := gc.refreshToken(ctx, tok); refreshErr == nil {
				verifiedEmail, _, err = gc.verifyTokenOnline(ctx, tok.AccessToken, expectedClientID)
			}
		}
		if err != nil {
			return nil, err
		}
	}

	if expectedEmail != "" && !strings.EqualFold(verifiedEmail, expectedEmail) {
		return nil, fmt.Errorf("verified token belongs to %q, expected %q", verifiedEmail, expectedEmail)
	}

	gc.tokens[accountKey] = tok
	return &VerifiedAccountInfo{
		AccountKey: accountKey,
		Email:      verifiedEmail,
		TokenPath:  loadedPath,
	}, nil
}

func resolveExpectedEmail(rawAccount string) string {
	if strings.Contains(rawAccount, "@") {
		return rawAccount
	}
	if isAutoAccount(rawAccount) {
		return ""
	}
	if mdPath := findAccountsMarkdownPath(); mdPath != "" {
		accounts := parseAccountsMarkdown(mdPath)
		if email, ok := accounts[rawAccount]; ok && email != "" {
			return strings.ToLower(strings.TrimSpace(email))
		}
	}
	return ""
}

func (gc *GoogleClient) ensureFreshTokenForVerify(ctx context.Context, accountKey string, tok *OAuthToken) (bool, error) {
	if tok.AccessToken != "" && (tok.Expiry.IsZero() || time.Until(tok.Expiry) > 2*time.Minute) {
		return false, nil
	}
	if tok.RefreshToken == "" {
		return false, fmt.Errorf("token for account %q is expired and has no refresh token", accountKey)
	}
	if err := gc.refreshToken(ctx, tok); err != nil {
		return false, fmt.Errorf("failed to refresh token for account %q: %w", accountKey, err)
	}
	return true, nil
}

func (gc *GoogleClient) expectedClientID() string {
	if err := gc.loadCredentials(); err == nil && gc.creds != nil {
		return strings.TrimSpace(gc.creds.Installed.ClientID)
	}
	return ""
}

func (gc *GoogleClient) verifyTokenOnline(ctx context.Context, accessToken, expectedClientID string) (string, int, error) {
	if strings.TrimSpace(accessToken) == "" {
		return "", 0, fmt.Errorf("empty access token")
	}

	email, statusCode, err := gc.queryTokenInfo(ctx, accessToken, expectedClientID)
	if err == nil && email != "" {
		return email, statusCode, nil
	}
	if statusCode == http.StatusBadRequest || statusCode == http.StatusUnauthorized {
		return "", statusCode, err
	}

	return gc.queryUserInfo(ctx, accessToken)
}

func (gc *GoogleClient) queryTokenInfo(ctx context.Context, accessToken, expectedClientID string) (string, int, error) {
	tokenInfoBase := gc.tokenInfoURL
	if tokenInfoBase == "" {
		tokenInfoBase = "https://oauth2.googleapis.com/tokeninfo"
	}
	endpoint := tokenInfoBase + "?access_token=" + url.QueryEscape(accessToken)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := gc.client.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnauthorized {
		body, _ := io.ReadAll(resp.Body)
		return "", resp.StatusCode, fmt.Errorf("token rejected by tokeninfo (%d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if resp.StatusCode != http.StatusOK {
		return "", resp.StatusCode, fmt.Errorf("tokeninfo returned status %d", resp.StatusCode)
	}

	var info struct {
		Email    string `json:"email"`
		Aud      string `json:"aud"`
		IssuedTo string `json:"issued_to"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return "", resp.StatusCode, err
	}

	aud := strings.TrimSpace(info.Aud)
	if aud == "" {
		aud = strings.TrimSpace(info.IssuedTo)
	}
	if expectedClientID != "" && aud != "" && aud != expectedClientID {
		return "", resp.StatusCode, fmt.Errorf("client ID mismatch: got %q, expected %q", aud, expectedClientID)
	}
	return strings.ToLower(strings.TrimSpace(info.Email)), resp.StatusCode, nil
}

func (gc *GoogleClient) queryUserInfo(ctx context.Context, accessToken string) (string, int, error) {
	userInfoEndpoint := gc.userInfoURL
	if userInfoEndpoint == "" {
		userInfoEndpoint = "https://www.googleapis.com/oauth2/v2/userinfo"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, userInfoEndpoint, nil)
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")

	resp, err := gc.client.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("failed verifying token with Google: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", resp.StatusCode, fmt.Errorf("userinfo returned status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var userInfo struct {
		Email string `json:"email"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&userInfo); err != nil {
		return "", resp.StatusCode, fmt.Errorf("failed decoding userinfo response: %w", err)
	}
	email := strings.ToLower(strings.TrimSpace(userInfo.Email))
	if email == "" {
		return "", resp.StatusCode, fmt.Errorf("verified token did not include an email address")
	}
	return email, resp.StatusCode, nil
}

func (gc *GoogleClient) loadCredentials() error {
	if gc.creds != nil {
		return nil
	}

	path := filepath.Join(gc.configDir, "credentials.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("credentials.json not found in %s: %w", gc.configDir, err)
	}

	var creds OAuthCredentials
	if err := json.Unmarshal(data, &creds); err != nil {
		return fmt.Errorf("failed parsing credentials.json: %w", err)
	}

	gc.creds = &creds
	return nil
}

func (gc *GoogleClient) loadTokenFromDisk(accountKey string) (*OAuthToken, error) {
	tok, _, err := gc.loadTokenFromDiskWithPath(accountKey)
	return tok, err
}

func (gc *GoogleClient) loadTokenFromDiskWithPath(accountKey string) (*OAuthToken, string, error) {
	candidates := gc.tokenCandidatesForAccount(accountKey)

	var tokenBytes []byte
	var loadedPath string
	for _, cand := range candidates {
		data, err := LoadTokenFile(cand)
		if err == nil && len(data) > 0 {
			tokenBytes = data
			loadedPath = cand
			break
		}
	}

	if tokenBytes == nil {
		return nil, "", fmt.Errorf("no valid token file found for %q", accountKey)
	}

	var raw struct {
		Token        string `json:"token"`
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		Expiry       string `json:"expiry"`
		ExpiresAt    int64  `json:"expires_at"`
		TokenType    string `json:"token_type"`
	}

	if err := json.Unmarshal(tokenBytes, &raw); err != nil {
		return nil, "", fmt.Errorf("failed parsing token JSON from %s: %w", loadedPath, err)
	}

	accessToken := raw.AccessToken
	if accessToken == "" {
		accessToken = raw.Token
	}

	token := &OAuthToken{
		AccessToken:  accessToken,
		RefreshToken: raw.RefreshToken,
		TokenType:    raw.TokenType,
	}

	if raw.Expiry != "" {
		if t, err := time.Parse(time.RFC3339, raw.Expiry); err == nil {
			token.Expiry = t
		} else if t, err := time.Parse("2006-01-02T15:04:05.999999999", raw.Expiry); err == nil {
			token.Expiry = t.UTC()
		}
	} else if raw.ExpiresAt > 0 {
		token.Expiry = time.Unix(raw.ExpiresAt, 0)
	}

	return token, loadedPath, nil
}

func (gc *GoogleClient) refreshToken(ctx context.Context, tok *OAuthToken) error {
	if err := gc.loadCredentials(); err != nil {
		return err
	}

	tokenURI := gc.creds.Installed.TokenURI
	if tokenURI == "" {
		tokenURI = "https://oauth2.googleapis.com/token"
	}

	params := url.Values{}
	params.Set("client_id", gc.creds.Installed.ClientID)
	params.Set("client_secret", gc.creds.Installed.ClientSecret)
	params.Set("refresh_token", tok.RefreshToken)
	params.Set("grant_type", "refresh_token")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURI, strings.NewReader(params.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := gc.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("token endpoint returned status %d: %s", resp.StatusCode, string(body))
	}

	var refreshResp struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
		TokenType   string `json:"token_type"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&refreshResp); err != nil {
		return err
	}

	tok.AccessToken = refreshResp.AccessToken
	tok.Expiry = time.Now().Add(time.Duration(refreshResp.ExpiresIn) * time.Second)
	return nil
}
