package workspace

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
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
	mu           sync.RWMutex
	configDir    string
	creds        *OAuthCredentials
	tokens       map[string]*OAuthToken
	client       *http.Client
	tokenInfoURL string
	userInfoURL  string
}

// VerifiedAccountInfo describes a verified Google account token found on disk.
type VerifiedAccountInfo struct {
	AccountKey string
	Email      string
	TokenPath  string
}

// AuthenticatedAccount represents an authenticated Google account discovered from the workspace config.
type AuthenticatedAccount struct {
	Alias string
	Email string
}

// ListAuthenticatedAccounts discovers all authenticated Google accounts configured for the
// productivity agent by inspecting email-named token files (token_<email>.json),
// google_accounts.json, and accounts.md/profile.md in ConfigDir.
// Each returned account is guaranteed to have a non-empty, unique Email and Alias, and a token file on disk.
func (gc *GoogleClient) ListAuthenticatedAccounts() []AuthenticatedAccount {
	gc.mu.RLock()
	configDir := gc.configDir
	gc.mu.RUnlock()

	if configDir == "" {
		configDir = "config"
	}

	aliasToEmail := make(map[string]string)
	emailToAlias := make(map[string]string)

	// 1. Load alias -> email mappings from <configDir>/google_accounts.json if present.
	googleAccountsPath := filepath.Join(configDir, "google_accounts.json")
	if data, err := os.ReadFile(googleAccountsPath); err == nil {
		var mapped map[string]string
		if json.Unmarshal(data, &mapped) == nil {
			for alias, email := range mapped {
				cleanAlias := strings.ToLower(strings.TrimSpace(alias))
				cleanEmail := strings.ToLower(strings.TrimSpace(email))
				if cleanAlias != "" && strings.Contains(cleanEmail, "@") {
					aliasToEmail[cleanAlias] = cleanEmail
					if _, exists := emailToAlias[cleanEmail]; !exists {
						emailToAlias[cleanEmail] = cleanAlias
					}
				}
			}
		}
	}

	// 2. Load alias -> email mappings from accounts.md / profile.md if present.
	if mdPath := findAccountsMarkdownPath(); mdPath != "" {
		for alias, email := range parseAccountsMarkdown(mdPath) {
			cleanAlias := strings.ToLower(strings.TrimSpace(alias))
			cleanEmail := strings.ToLower(strings.TrimSpace(email))
			if cleanAlias != "" && strings.Contains(cleanEmail, "@") {
				if _, exists := aliasToEmail[cleanAlias]; !exists {
					aliasToEmail[cleanAlias] = cleanEmail
				}
				if _, exists := emailToAlias[cleanEmail]; !exists {
					emailToAlias[cleanEmail] = cleanAlias
				}
			}
		}
	}

	discovered := make(map[string]string) // email -> alias

	// 3. Scan configDir for email-named token files: token_<email>.json
	if entries, err := os.ReadDir(configDir); err == nil {
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			name := entry.Name()
			if !strings.HasPrefix(name, "token_") || !strings.HasSuffix(name, ".json") {
				continue
			}
			accountPart := strings.TrimSuffix(strings.TrimPrefix(name, "token_"), ".json")
			cleanEmail := strings.ToLower(strings.TrimSpace(accountPart))
			if !strings.Contains(cleanEmail, "@") {
				continue
			}
			if info, err := entry.Info(); err != nil || info.Size() == 0 {
				continue
			}
			alias := emailToAlias[cleanEmail]
			if alias == "" {
				alias = strings.Split(cleanEmail, "@")[0]
			}
			discovered[cleanEmail] = alias
		}
	}

	// 4. Include mapped accounts from google_accounts.json / accounts.md that have a token file in configDir.
	for alias, email := range aliasToEmail {
		if _, exists := discovered[email]; exists {
			continue
		}
		if gc.hasTokenFileOnDisk(configDir, alias, email) {
			discovered[email] = alias
		}
	}

	if len(discovered) == 0 {
		return nil
	}

	emails := make([]string, 0, len(discovered))
	for email := range discovered {
		emails = append(emails, email)
	}
	sort.Strings(emails)

	usedAliases := make(map[string]bool, len(emails))
	results := make([]AuthenticatedAccount, 0, len(emails))
	for _, email := range emails {
		alias := discovered[email]
		if alias == "" || usedAliases[alias] {
			alias = email
		}
		usedAliases[alias] = true
		results = append(results, AuthenticatedAccount{
			Alias: alias,
			Email: email,
		})
	}

	return results
}

func (gc *GoogleClient) hasTokenFileOnDisk(configDir, alias, email string) bool {
	candidates := []string{
		filepath.Join(configDir, fmt.Sprintf("token_%s.json", email)),
		filepath.Join(configDir, fmt.Sprintf("token_%s.json", sanitizeFilename(email))),
		filepath.Join(configDir, fmt.Sprintf("token_%s.json", alias)),
		filepath.Join(configDir, fmt.Sprintf("token_%s.json", sanitizeFilename(alias))),
	}
	for _, path := range candidates {
		if info, err := os.Stat(path); err == nil && !info.IsDir() && info.Size() > 0 {
			return true
		}
	}
	return false
}

func isAutoAccount(account string) bool {
	switch strings.TrimSpace(strings.ToLower(account)) {
	case "", "default", "auto", "any", "none":
		return true
	default:
		return false
	}
}

func NewGoogleClient(configDir string) *GoogleClient {
	if configDir == "" {
		configDir = "config"
	}
	return &GoogleClient{
		configDir: configDir,
		tokens:    make(map[string]*OAuthToken),
		client:    &http.Client{Timeout: 30 * time.Second},
	}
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
	token, err := gc.GetAccessToken(ctx, account)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	return gc.client.Do(req)
}

// VerifyAccount checks whether an existing token for the requested account is present,
// valid (refreshing if needed), issued for this OAuth client, and matches the expected email.
func (gc *GoogleClient) VerifyAccount(ctx context.Context, account string) (*VerifiedAccountInfo, error) {
	rawAccount := strings.TrimSpace(strings.ToLower(account))
	expectedEmail := ""
	if strings.Contains(rawAccount, "@") {
		expectedEmail = rawAccount
	} else if !isAutoAccount(rawAccount) {
		if mdPath := findAccountsMarkdownPath(); mdPath != "" {
			accounts := parseAccountsMarkdown(mdPath)
			if email, ok := accounts[rawAccount]; ok && email != "" {
				expectedEmail = strings.ToLower(strings.TrimSpace(email))
			}
		}
	}

	gc.mu.Lock()
	defer gc.mu.Unlock()

	accountKey := gc.resolveAccountKey(rawAccount)
	tok, loadedPath, err := gc.loadTokenFromDiskWithPath(accountKey)
	if err != nil {
		return nil, fmt.Errorf("failed to load token for account %q: %w", accountKey, err)
	}

	refreshed := false
	if tok.AccessToken == "" || (!tok.Expiry.IsZero() && time.Until(tok.Expiry) <= 2*time.Minute) {
		if tok.RefreshToken == "" {
			return nil, fmt.Errorf("token for account %q is expired and has no refresh token", accountKey)
		}
		if err := gc.refreshToken(ctx, tok); err != nil {
			return nil, fmt.Errorf("failed to refresh token for account %q: %w", accountKey, err)
		}
		refreshed = true
	}

	expectedClientID := ""
	if err := gc.loadCredentials(); err == nil && gc.creds != nil {
		expectedClientID = strings.TrimSpace(gc.creds.Installed.ClientID)
	}

	verifiedEmail, statusCode, err := gc.verifyTokenOnline(ctx, tok.AccessToken, expectedClientID)
	if err != nil {
		// Retry once after refreshing if tokeninfo rejected a potentially revoked/stale access token.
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

func (gc *GoogleClient) verifyTokenOnline(ctx context.Context, accessToken, expectedClientID string) (string, int, error) {
	if strings.TrimSpace(accessToken) == "" {
		return "", 0, fmt.Errorf("empty access token")
	}

	tokenInfoBase := gc.tokenInfoURL
	if tokenInfoBase == "" {
		tokenInfoBase = "https://oauth2.googleapis.com/tokeninfo"
	}
	tokenInfoEndpoint := tokenInfoBase + "?access_token=" + url.QueryEscape(accessToken)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, tokenInfoEndpoint, nil)
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := gc.client.Do(req)
	if err == nil {
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			var info struct {
				Email    string `json:"email"`
				Aud      string `json:"aud"`
				IssuedTo string `json:"issued_to"`
			}
			if decErr := json.NewDecoder(resp.Body).Decode(&info); decErr == nil {
				aud := strings.TrimSpace(info.Aud)
				if aud == "" {
					aud = strings.TrimSpace(info.IssuedTo)
				}
				if expectedClientID != "" && aud != "" && aud != expectedClientID {
					return "", resp.StatusCode, fmt.Errorf("client ID mismatch: got %q, expected %q", aud, expectedClientID)
				}
				email := strings.ToLower(strings.TrimSpace(info.Email))
				if email != "" {
					return email, resp.StatusCode, nil
				}
			}
		} else if resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnauthorized {
			body, _ := io.ReadAll(resp.Body)
			return "", resp.StatusCode, fmt.Errorf("token rejected by tokeninfo (%d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
		}
	}

	// Fallback to userinfo endpoint if tokeninfo did not return an email or encountered a transient error.
	userInfoEndpoint := gc.userInfoURL
	if userInfoEndpoint == "" {
		userInfoEndpoint = "https://www.googleapis.com/oauth2/v2/userinfo"
	}
	uReq, uErr := http.NewRequestWithContext(ctx, http.MethodGet, userInfoEndpoint, nil)
	if uErr != nil {
		return "", 0, uErr
	}
	uReq.Header.Set("Authorization", "Bearer "+accessToken)
	uReq.Header.Set("Accept", "application/json")

	uResp, uErr := gc.client.Do(uReq)
	if uErr != nil {
		return "", 0, fmt.Errorf("failed verifying token with Google: %w", uErr)
	}
	defer uResp.Body.Close()

	if uResp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(uResp.Body)
		return "", uResp.StatusCode, fmt.Errorf("userinfo returned status %d: %s", uResp.StatusCode, strings.TrimSpace(string(body)))
	}

	var userInfo struct {
		Email string `json:"email"`
	}
	if err := json.NewDecoder(uResp.Body).Decode(&userInfo); err != nil {
		return "", uResp.StatusCode, fmt.Errorf("failed decoding userinfo response: %w", err)
	}
	email := strings.ToLower(strings.TrimSpace(userInfo.Email))
	if email == "" {
		return "", uResp.StatusCode, fmt.Errorf("verified token did not include an email address")
	}
	return email, uResp.StatusCode, nil
}

func (gc *GoogleClient) resolveAccountKey(account string) string {
	account = strings.TrimSpace(strings.ToLower(account))
	if isAutoAccount(account) {
		if mdPath := findAccountsMarkdownPath(); mdPath != "" {
			if pref := getPreferredAlias(mdPath); pref != "" {
				return pref
			}
			accounts := parseAccountsMarkdown(mdPath)
			for alias := range accounts {
				return alias
			}
		}
		return "default"
	}

	// If account is a raw email, resolve its configured alias from accounts.md
	if strings.Contains(account, "@") {
		if mdPath := findAccountsMarkdownPath(); mdPath != "" {
			accounts := parseAccountsMarkdown(mdPath)
			for alias, email := range accounts {
				if strings.EqualFold(email, account) {
					return alias
				}
			}
		}
	}

	return sanitizeFilename(account)
}

func getPreferredAlias(path string) string {
	if path == "" {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "- preferred_email_alias:") || strings.HasPrefix(line, "* preferred_email_alias:") {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 {
				return strings.ToLower(strings.TrimSpace(parts[1]))
			}
		}
	}
	return ""
}

func findAccountsMarkdownPath() string {
	checkNames := []string{"profile.md", "accounts.md", "core_profile.md"}
	if dir := os.Getenv("AI_ASSISTANT_MEMORY_DIR"); dir != "" {
		for _, name := range checkNames {
			p := filepath.Join(dir, name)
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
	}

	// Check system.json if present
	for _, sysJSON := range []string{"config/system.json", "not_comit/system.json", "system.json"} {
		if data, err := os.ReadFile(sysJSON); err == nil {
			var m map[string]interface{}
			if json.Unmarshal(data, &m) == nil {
				if memDir, ok := m["memory_dir"].(string); ok && memDir != "" {
					for _, name := range checkNames {
						p := filepath.Join(memDir, name)
						if _, err := os.Stat(p); err == nil {
							return p
						}
					}
				}
				if wsDir, ok := m["workspace_dir"].(string); ok && wsDir != "" {
					for _, name := range checkNames {
						p := filepath.Join(wsDir, "Memory", name)
						if _, err := os.Stat(p); err == nil {
							return p
						}
					}
				}
			}
		}
	}

	if home, err := os.UserHomeDir(); err == nil {
		for _, name := range checkNames {
			p := filepath.Join(home, ".config", "ai-assistant", "memory", name)
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
	}

	for _, cand := range []string{
		"workspace/Memory/profile.md",
		"Memory/profile.md",
		"workspace/Memory/accounts.md",
		"Memory/accounts.md",
		"config/accounts.md",
	} {
		if _, err := os.Stat(cand); err == nil {
			return cand
		}
	}
	return ""
}

func parseAccountsMarkdown(path string) map[string]string {
	result := make(map[string]string)
	if path == "" {
		return result
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return result
	}

	reBracket := regexp.MustCompile(`^\[([a-zA-Z0-9_\-\.,\s]+)\]\s*([^\s\(]+)`)
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "- ") && !strings.HasPrefix(line, "* ") {
			continue
		}
		item := strings.TrimSpace(line[2:])
		if m := reBracket.FindStringSubmatch(item); len(m) > 2 {
			email := strings.ToLower(strings.TrimSpace(m[2]))
			if strings.Contains(email, "@") {
				rawTags := strings.Split(m[1], ",")
				for _, tag := range rawTags {
					cleanTag := strings.ToLower(strings.TrimSpace(tag))
					if cleanTag != "" {
						result[cleanTag] = email
					}
				}
			}
		} else if strings.Contains(item, ":") {
			parts := strings.SplitN(item, ":", 2)
			alias := strings.ToLower(strings.TrimSpace(parts[0]))
			email := strings.ToLower(strings.TrimSpace(parts[1]))
			if strings.Contains(email, "@") {
				result[alias] = email
			}
		}
	}
	return result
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
	var candidates []string

	if !isAutoAccount(accountKey) {
		candidates = append(candidates,
			filepath.Join(gc.configDir, fmt.Sprintf("token_%s.json", accountKey)),
			filepath.Join(gc.configDir, fmt.Sprintf("token_%s.json", sanitizeFilename(accountKey))),
		)
	}

	// If accountKey is mapped in accounts.md, resolve its corresponding email or alias
	if mdPath := findAccountsMarkdownPath(); mdPath != "" {
		accounts := parseAccountsMarkdown(mdPath)
		if email, ok := accounts[accountKey]; ok && email != "" {
			candidates = append(candidates,
				filepath.Join(gc.configDir, fmt.Sprintf("token_%s.json", email)),
				filepath.Join(gc.configDir, fmt.Sprintf("token_%s.json", sanitizeFilename(email))),
			)
		}
		for alias, email := range accounts {
			if strings.EqualFold(email, accountKey) {
				candidates = append(candidates,
					filepath.Join(gc.configDir, fmt.Sprintf("token_%s.json", alias)),
				)
			}
		}
	}

	// Only allow generic fallback tokens if accountKey was explicitly default or empty
	if isAutoAccount(accountKey) {
		if mdPath := findAccountsMarkdownPath(); mdPath != "" {
			if pref := getPreferredAlias(mdPath); pref != "" {
				candidates = append(candidates, filepath.Join(gc.configDir, fmt.Sprintf("token_%s.json", pref)))
			}
		}
		candidates = append(candidates,
			filepath.Join(gc.configDir, "token.json"),
			filepath.Join(gc.configDir, "token_default.json"),
		)
	}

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

func sanitizeFilename(s string) string {
	var buf bytes.Buffer
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '@' || r == '.' {
			buf.WriteRune(r)
		}
	}
	return buf.String()
}
