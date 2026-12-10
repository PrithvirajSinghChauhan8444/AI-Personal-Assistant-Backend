package workspace

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// AuthenticatedAccount represents an authenticated Google account discovered from the workspace config.
type AuthenticatedAccount struct {
	Alias string
	Email string
}

var bracketedAccountPattern = regexp.MustCompile(`^\[([a-zA-Z0-9_\-\.,\s]+)\]\s*([^\s\(]+)`)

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

	aliasToEmail, emailToAlias := loadConfiguredAccountAliases(configDir)
	discovered := scanEmailTokenFiles(configDir, emailToAlias)

	for alias, email := range aliasToEmail {
		if _, exists := discovered[email]; exists {
			continue
		}
		if hasTokenFileOnDisk(configDir, alias, email) {
			discovered[email] = alias
		}
	}

	return formatDiscoveredAccounts(discovered)
}

func loadConfiguredAccountAliases(configDir string) (map[string]string, map[string]string) {
	aliasToEmail := make(map[string]string)
	emailToAlias := make(map[string]string)

	mergeAlias := func(alias, email string, overwrite bool) {
		cleanAlias := strings.ToLower(strings.TrimSpace(alias))
		cleanEmail := strings.ToLower(strings.TrimSpace(email))
		if cleanAlias == "" || !strings.Contains(cleanEmail, "@") {
			return
		}
		if overwrite || aliasToEmail[cleanAlias] == "" {
			aliasToEmail[cleanAlias] = cleanEmail
		}
		if _, exists := emailToAlias[cleanEmail]; !exists {
			emailToAlias[cleanEmail] = cleanAlias
		}
	}

	googleAccountsPath := filepath.Join(configDir, "google_accounts.json")
	if data, err := os.ReadFile(googleAccountsPath); err == nil {
		var mapped map[string]string
		if json.Unmarshal(data, &mapped) == nil {
			for alias, email := range mapped {
				mergeAlias(alias, email, true)
			}
		}
	}

	if mdPath := findAccountsMarkdownPath(); mdPath != "" {
		for alias, email := range parseAccountsMarkdown(mdPath) {
			mergeAlias(alias, email, false)
		}
	}

	return aliasToEmail, emailToAlias
}

func scanEmailTokenFiles(configDir string, emailToAlias map[string]string) map[string]string {
	discovered := make(map[string]string)
	entries, err := os.ReadDir(configDir)
	if err != nil {
		return discovered
	}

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
	return discovered
}

func formatDiscoveredAccounts(discovered map[string]string) []AuthenticatedAccount {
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

func hasTokenFileOnDisk(configDir, alias, email string) bool {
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

func (gc *GoogleClient) tokenCandidatesForAccount(accountKey string) []string {
	var candidates []string

	if !isAutoAccount(accountKey) {
		candidates = append(candidates,
			filepath.Join(gc.configDir, fmt.Sprintf("token_%s.json", accountKey)),
			filepath.Join(gc.configDir, fmt.Sprintf("token_%s.json", sanitizeFilename(accountKey))),
		)
	}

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

	return candidates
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
		if found := firstExistingInDir(dir, checkNames); found != "" {
			return found
		}
	}

	for _, sysJSON := range []string{"config/system.json", "not_comit/system.json", "system.json"} {
		if found := findAccountsPathFromSystemConfig(sysJSON, checkNames); found != "" {
			return found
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

func firstExistingInDir(dir string, names []string) string {
	for _, name := range names {
		p := filepath.Join(dir, name)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

func findAccountsPathFromSystemConfig(sysJSON string, checkNames []string) string {
	data, err := os.ReadFile(sysJSON)
	if err != nil {
		return ""
	}
	var m map[string]interface{}
	if json.Unmarshal(data, &m) != nil {
		return ""
	}
	if memDir, ok := m["memory_dir"].(string); ok && memDir != "" {
		if found := firstExistingInDir(memDir, checkNames); found != "" {
			return found
		}
	}
	if wsDir, ok := m["workspace_dir"].(string); ok && wsDir != "" {
		if found := firstExistingInDir(filepath.Join(wsDir, "Memory"), checkNames); found != "" {
			return found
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

	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "- ") && !strings.HasPrefix(line, "* ") {
			continue
		}
		item := strings.TrimSpace(line[2:])
		if m := bracketedAccountPattern.FindStringSubmatch(item); len(m) > 2 {
			email := strings.ToLower(strings.TrimSpace(m[2]))
			if !strings.Contains(email, "@") {
				continue
			}
			for _, tag := range strings.Split(m[1], ",") {
				if cleanTag := strings.ToLower(strings.TrimSpace(tag)); cleanTag != "" {
					result[cleanTag] = email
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

func sanitizeFilename(s string) string {
	var buf bytes.Buffer
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '@' || r == '.' {
			buf.WriteRune(r)
		}
	}
	return buf.String()
}
