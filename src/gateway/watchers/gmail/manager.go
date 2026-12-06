package gmail

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"assistant/src/tools/workspace"
)

// ManagerConfig holds runtime options for WatcherManager.
type ManagerConfig struct {
	ConfigDir    string
	Gateway      TurnDispatcher
	GoogleClient *workspace.GoogleClient
	WatcherCfg   WatcherConfig
}

// WatcherManager coordinates background email watchers across all configured Google accounts.
type WatcherManager struct {
	mu             sync.RWMutex
	cfg            ManagerConfig
	classifier     *EmailClassifier
	watchers       map[string]*AccountWatcher
	intercepted    []InterceptedEmail
	maxIntercepted int
	running        bool
	sessionID      string
}

// NewWatcherManager initializes a WatcherManager with system dependencies.
func NewWatcherManager(cfg ManagerConfig) *WatcherManager {
	if cfg.ConfigDir == "" {
		cfg.ConfigDir = "config"
	}
	if cfg.GoogleClient == nil {
		cfg.GoogleClient = workspace.NewGoogleClient(cfg.ConfigDir)
	}
	return &WatcherManager{
		cfg:            cfg,
		classifier:     NewEmailClassifier(nil),
		watchers:       make(map[string]*AccountWatcher),
		maxIntercepted: 100,
	}
}

// SetSessionID sets the active session ID across all account watchers.
func (m *WatcherManager) SetSessionID(sessionID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessionID = sessionID
	for _, w := range m.watchers {
		w.SetSessionID(sessionID)
	}
}

// GetSessionID retrieves the currently bound active session ID.
func (m *WatcherManager) GetSessionID() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.sessionID
}

// Start discovers configured accounts and starts watchers in background goroutines.
func (m *WatcherManager) Start(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.running {
		return nil
	}

	accounts := m.discoverAccounts(ctx)
	if len(accounts) == 0 {
		fmt.Fprintf(os.Stderr, "ℹ️ [Gmail Watcher] No enabled Google accounts found (checked Google login manager in %s and overrides in %s); watcher idle\n", m.cfg.ConfigDir, filepath.Join(m.cfg.ConfigDir, "gmail_watcher.json"))
		return nil
	}

	// Register all discovered user emails to ensure accurate self-mail classification
	for _, acc := range accounts {
		if acc.Email != "" {
			m.classifier.RegisterEmail(acc.Email)
		}
	}

	fetcher := NewGoogleMailFetcher(m.cfg.GoogleClient)

	for _, acc := range accounts {
		deps := Dependencies{
			Tokens:        m.cfg.GoogleClient,
			Fetcher:       fetcher,
			Classifier:    m.classifier,
			Gateway:       m.cfg.Gateway,
			OnIntercepted: m.recordIntercepted,
		}
		watcher := NewAccountWatcher(acc, m.cfg.WatcherCfg, deps)
		if m.sessionID != "" {
			watcher.SetSessionID(m.sessionID)
		}
		if err := watcher.Start(ctx); err == nil {
			m.watchers[acc.Alias] = watcher
			fmt.Fprintf(os.Stderr, "🚀 [Gmail Watcher %s] Started background watcher for %s\n", acc.Alias, acc.Email)
		} else {
			fmt.Fprintf(os.Stderr, "⚠️ [Gmail Watcher %s] Failed to start watcher for %s: %v\n", acc.Alias, acc.Email, err)
		}
	}

	m.running = true
	return nil
}

// Stop cleanly terminates all running account watchers.
func (m *WatcherManager) Stop() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	var firstErr error
	for _, watcher := range m.watchers {
		if err := watcher.Stop(); err != nil && firstErr == nil {
			firstErr = err
		}
	}

	m.watchers = make(map[string]*AccountWatcher)
	m.running = false
	return firstErr
}

// Status returns a snapshot of each account watcher's operational status.
func (m *WatcherManager) Status() map[string]WatcherStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()

	res := make(map[string]WatcherStatus, len(m.watchers))
	for alias, watcher := range m.watchers {
		res[alias] = watcher.Status()
	}
	return res
}

// Running reports whether the manager is actively supervising watchers.
func (m *WatcherManager) Running() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.running
}

// InterceptedEmails returns a snapshot of recent emails intercepted by the daemon, newest first.
func (m *WatcherManager) InterceptedEmails() []InterceptedEmail {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]InterceptedEmail, len(m.intercepted))
	copy(out, m.intercepted)
	return out
}

func (m *WatcherManager) recordIntercepted(email InterceptedEmail) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.intercepted = append([]InterceptedEmail{email}, m.intercepted...)
	if m.maxIntercepted > 0 && len(m.intercepted) > m.maxIntercepted {
		m.intercepted = m.intercepted[:m.maxIntercepted]
	}
}

// discoverAccounts loads all authenticated Google accounts from the workspace Google login
// manager (GoogleClient) and applies optional on/off overrides from config/gmail_watcher.json.
// All authenticated accounts are watched ("on") by default unless explicitly turned "off".
func (m *WatcherManager) discoverAccounts(_ context.Context) []WatchedAccount {
	disabledEmails := make(map[string]bool)

	configPath := filepath.Join(m.cfg.ConfigDir, "gmail_watcher.json")
	if data, err := os.ReadFile(configPath); err == nil {
		type AccountConfig struct {
			AccountEmail string `json:"account_email"`
			Email        string `json:"email"`
			Status       string `json:"status"`
			Enabled      *bool  `json:"enabled"`
		}

		type WatcherConfigFile struct {
			Enabled  *bool           `json:"enabled"`
			Accounts []AccountConfig `json:"accounts"`
		}

		var parsed WatcherConfigFile
		if err := json.Unmarshal(data, &parsed); err == nil {
			if parsed.Enabled != nil && !*parsed.Enabled {
				return nil
			}
			for _, acc := range parsed.Accounts {
				email := strings.ToLower(strings.TrimSpace(acc.AccountEmail))
				if email == "" {
					email = strings.ToLower(strings.TrimSpace(acc.Email))
				}
				if email == "" {
					continue
				}

				isOff := false
				if status := strings.ToLower(strings.TrimSpace(acc.Status)); status != "" {
					isOff = status == "off"
				} else if acc.Enabled != nil {
					isOff = !*acc.Enabled
				}
				disabledEmails[email] = isOff
			}
		}
	}

	client := m.cfg.GoogleClient
	if client == nil {
		client = workspace.NewGoogleClient(m.cfg.ConfigDir)
	}

	authAccounts := client.ListAuthenticatedAccounts()
	if len(authAccounts) == 0 {
		return nil
	}

	results := make([]WatchedAccount, 0, len(authAccounts))
	for _, acc := range authAccounts {
		if disabledEmails[acc.Email] {
			continue
		}
		results = append(results, WatchedAccount{
			Alias: acc.Alias,
			Email: acc.Email,
		})
	}
	return results
}
