package gmail

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

// WatcherConfig defines timing and network parameters for an AccountWatcher.
type WatcherConfig struct {
	IMAPHost       string
	IdleTimeout    time.Duration
	KeepAliveCycle time.Duration
	PollInterval   time.Duration
	BackoffMin     time.Duration
	BackoffMax     time.Duration
	SeenCacheLimit int
}

// DefaultWatcherConfig returns balanced production defaults.
func DefaultWatcherConfig() WatcherConfig {
	return WatcherConfig{
		IMAPHost:       "imap.gmail.com:993",
		IdleTimeout:    25 * time.Second,
		KeepAliveCycle: 20 * time.Minute,
		PollInterval:   60 * time.Second,
		BackoffMin:     5 * time.Second,
		BackoffMax:     60 * time.Second,
		SeenCacheLimit: 500,
	}
}

// Dependencies encapsulates external collaborators for the watcher.
type Dependencies struct {
	Tokens        TokenProvider
	Fetcher       MailFetcher
	Stream        IMAPStream
	Classifier    *EmailClassifier
	Gateway       TurnDispatcher
	OnIntercepted func(InterceptedEmail)
}

// AccountWatcher maintains a persistent IMAP IDLE connection for a single account.
type AccountWatcher struct {
	mu              sync.RWMutex
	account         WatchedAccount
	config          WatcherConfig
	deps            Dependencies
	status          WatcherStatus
	cancel          context.CancelFunc
	wg              sync.WaitGroup
	seenIDs         map[string]time.Time
	seenOrder       []string
	resolvedAccount string
	historyID       string
	baselineSeeded  bool
}

// NewAccountWatcher initializes a watcher instance for a specific Google account.
func NewAccountWatcher(account WatchedAccount, cfg WatcherConfig, deps Dependencies) *AccountWatcher {
	if cfg.IMAPHost == "" {
		cfg = DefaultWatcherConfig()
	}
	if cfg.SeenCacheLimit <= 0 {
		cfg.SeenCacheLimit = DefaultWatcherConfig().SeenCacheLimit
	}
	return &AccountWatcher{
		account:   account,
		config:    cfg,
		deps:      deps,
		status:    StatusStopped,
		seenIDs:   make(map[string]time.Time),
		seenOrder: make([]string, 0, cfg.SeenCacheLimit),
	}
}

// Name returns the identifier for this account watcher.
func (w *AccountWatcher) Name() string {
	return fmt.Sprintf("gmail_watcher_%s", w.account.Alias)
}

// Status returns current lifecycle status safely.
func (w *AccountWatcher) Status() WatcherStatus {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.status
}

// Start spawns the background monitoring loop.
func (w *AccountWatcher) Start(ctx context.Context) error {
	w.mu.Lock()
	if w.status == StatusRunning {
		w.mu.Unlock()
		return nil
	}

	watchCtx, cancel := context.WithCancel(ctx)
	w.cancel = cancel
	w.status = StatusStarting
	w.mu.Unlock()

	w.wg.Add(1)
	go w.runSupervisor(watchCtx)

	return nil
}

// Stop cleanly terminates the watcher loop.
func (w *AccountWatcher) Stop() error {
	w.mu.Lock()
	if w.cancel != nil {
		w.cancel()
	}
	w.status = StatusStopped
	w.mu.Unlock()

	if w.deps.Stream != nil {
		_ = w.deps.Stream.Close()
	}

	w.wg.Wait()
	return nil
}

func (w *AccountWatcher) runSupervisor(ctx context.Context) {
	defer w.wg.Done()
	backoff := w.config.BackoffMin

	for {
		select {
		case <-ctx.Done():
			return
		default:
			err := w.runWatchSession(ctx)
			if err != nil && ctx.Err() == nil {
				w.setStatus(StatusError)
				errStr := err.Error()
				if strings.Contains(errStr, "invalid_grant") || strings.Contains(errStr, "expired or revoked") {
					fmt.Fprintf(os.Stderr, "⚠️ [Gmail Watcher %s] OAuth token is expired or revoked. Disabling watcher for %s until re-authenticated via scripts/auth_google.py --account %s\n", w.account.Alias, w.authAccount(), w.authAccount())
					return // Permanent auth failure: terminate goroutine rather than spamming
				}
				fmt.Fprintf(os.Stderr, "⚠️ [Gmail Watcher %s] Session error: %v (retrying in %v)\n", w.account.Alias, err, backoff)
				select {
				case <-ctx.Done():
					return
				case <-time.After(backoff):
				}
				backoff = minDuration(backoff*2, w.config.BackoffMax)
			} else {
				backoff = w.config.BackoffMin
			}
		}
	}
}

func (w *AccountWatcher) runWatchSession(ctx context.Context) error {
	account, token, err := w.resolveAccessToken(ctx)
	if err != nil {
		return fmt.Errorf("token error for %s: %w", w.authAccount(), err)
	}
	w.setResolvedAccount(account)

	if err := w.seedBaseline(ctx); err != nil {
		return fmt.Errorf("baseline sync error for %s: %w", account, err)
	}

	if w.deps.Stream == nil {
		w.deps.Stream = NewTLSIMAPStream()
	}

	if err := w.establishIMAP(ctx, token); err != nil {
		// Fallback to REST polling if IMAP protocol is unavailable
		fmt.Fprintf(os.Stderr, "ℹ️ [Gmail Watcher %s] IMAP unavailable (%v); falling back to REST polling every %v for %s\n", w.account.Alias, err, w.config.PollInterval, account)
		return w.pollFallback(ctx)
	}

	w.setStatus(StatusRunning)
	fmt.Fprintf(os.Stderr, "✅ [Gmail Watcher %s] Connected to %s (IMAP IDLE active for %s)\n", w.account.Alias, w.config.IMAPHost, account)
	defer func() { _ = w.deps.Stream.Close() }()
	return w.idleEventLoop(ctx)
}

func (w *AccountWatcher) establishIMAP(ctx context.Context, token string) error {
	if err := w.deps.Stream.Connect(ctx, w.config.IMAPHost); err != nil {
		return err
	}
	if err := w.deps.Stream.AuthenticateXOAUTH2(w.account.Email, token); err != nil {
		_ = w.deps.Stream.Close()
		return err
	}
	if err := w.deps.Stream.SelectMailbox("INBOX"); err != nil {
		_ = w.deps.Stream.Close()
		return err
	}
	return nil
}

func (w *AccountWatcher) idleEventLoop(ctx context.Context) error {
	if err := w.deps.Stream.EnterIDLE(); err != nil {
		return err
	}
	cycleStart := time.Now()

	for {
		if ctx.Err() != nil {
			_ = w.deps.Stream.ExitIDLE()
			return ctx.Err()
		}

		remaining := w.config.KeepAliveCycle - time.Since(cycleStart)
		if remaining <= 0 {
			if err := w.deps.Stream.ExitIDLE(); err != nil {
				return err
			}
			return nil
		}

		hasUpdate, err := w.deps.Stream.WaitForUpdate(ctx, minDuration(w.config.IdleTimeout, remaining))
		if err != nil {
			return err
		}
		if !hasUpdate {
			continue
		}

		if err := w.deps.Stream.ExitIDLE(); err != nil {
			return err
		}
		w.handleMailboxUpdate(ctx)

		if err := w.deps.Stream.EnterIDLE(); err != nil {
			return err
		}
		cycleStart = time.Now()
	}
}

func (w *AccountWatcher) seedBaseline(ctx context.Context) error {
	if w.deps.Fetcher == nil {
		return nil
	}

	account := w.getResolvedAccount()
	if hf, ok := w.deps.Fetcher.(HistoryMailFetcher); ok {
		// Preserve an existing history cursor across KeepAliveCycle reconnects.
		if w.getHistoryID() != "" {
			return nil
		}
		historyID, err := hf.CurrentHistoryID(ctx, account)
		if err != nil {
			return err
		}
		w.setHistoryID(historyID)
		return nil
	}

	if w.isBaselineSeeded() {
		return nil
	}
	existing, err := w.deps.Fetcher.FetchUnread(ctx, account, 50)
	if err != nil {
		return err
	}
	for _, msg := range existing {
		w.markSeen(msg.ID)
	}
	w.setBaselineSeeded(true)
	return nil
}

func (w *AccountWatcher) handleMailboxUpdate(ctx context.Context) {
	if w.deps.Fetcher == nil {
		return
	}

	if hf, ok := w.deps.Fetcher.(HistoryMailFetcher); ok {
		w.handleHistoryUpdate(ctx, hf)
		return
	}

	if !w.isBaselineSeeded() {
		if err := w.seedBaseline(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "⚠️ [Gmail Watcher %s] Failed to seed unread baseline: %v\n", w.account.Alias, err)
		}
		return
	}

	emails, err := w.deps.Fetcher.FetchUnread(ctx, w.getResolvedAccount(), 5)
	if err != nil || len(emails) == 0 {
		return
	}
	w.processNewEmails(ctx, emails)
}

func (w *AccountWatcher) handleHistoryUpdate(ctx context.Context, hf HistoryMailFetcher) {
	startID := w.getHistoryID()
	if startID == "" {
		if err := w.seedBaseline(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "⚠️ [Gmail Watcher %s] Failed to initialize history cursor: %v\n", w.account.Alias, err)
		}
		return
	}

	account := w.getResolvedAccount()
	emails, nextHistoryID, err := hf.FetchHistoryAdded(ctx, account, startID)
	if errors.Is(err, ErrHistoryExpired) {
		fmt.Fprintf(os.Stderr, "ℹ️ [Gmail Watcher %s] History cursor expired; re-anchoring to current mailbox state\n", w.account.Alias)
		w.setHistoryID("")
		if seedErr := w.seedBaseline(ctx); seedErr != nil {
			fmt.Fprintf(os.Stderr, "⚠️ [Gmail Watcher %s] Failed to re-anchor history cursor: %v\n", w.account.Alias, seedErr)
		}
		return
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "⚠️ [Gmail Watcher %s] History fetch failed: %v\n", w.account.Alias, err)
		return
	}
	if nextHistoryID != "" {
		w.setHistoryID(nextHistoryID)
	}
	w.processNewEmails(ctx, emails)
}

func (w *AccountWatcher) processNewEmails(ctx context.Context, emails []EmailSummary) {
	for _, msg := range emails {
		if w.markSeen(msg.ID) {
			fmt.Fprintf(os.Stderr, "📬 [Gmail Watcher %s] Intercepted email from %s: %s\n", w.account.Alias, msg.From, msg.Subject)
			w.recordIntercepted(msg)
			w.dispatchEmailTurn(ctx, msg)
		}
	}
}

func (w *AccountWatcher) recordIntercepted(msg EmailSummary) {
	if w.deps.OnIntercepted == nil {
		return
	}
	isSelf := w.deps.Classifier != nil && w.deps.Classifier.IsSelfMail(msg.From)
	w.deps.OnIntercepted(InterceptedEmail{
		EmailSummary:  msg,
		Alias:         w.account.Alias,
		SelfMail:      isSelf,
		InterceptedAt: time.Now().UTC(),
	})
}

func (w *AccountWatcher) pollFallback(ctx context.Context) error {
	w.setStatus(StatusRunning)
	ticker := time.NewTicker(w.config.PollInterval)
	defer ticker.Stop()

	w.handleMailboxUpdate(ctx)

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			w.handleMailboxUpdate(ctx)
		}
	}
}

const defaultAutonomousTurnTimeout = 4 * time.Minute

func (w *AccountWatcher) dispatchEmailTurn(ctx context.Context, msg EmailSummary) {
	if w.deps.Gateway == nil || w.deps.Classifier == nil {
		return
	}

	req := w.deps.Classifier.BuildInboundTurn(msg)
	// Autonomous triage always runs in the single dedicated Gmail watcher session; sending
	// it to the user's active session buried the real task under email digests (see issue 2026-12-07).
	req.SessionID = w.ProactiveSessionID()

	turnCtx, cancel := context.WithTimeout(ctx, defaultAutonomousTurnTimeout)
	eventCh, _, err := w.deps.Gateway.SubmitTurn(turnCtx, req)
	if err != nil {
		cancel()
		fmt.Fprintf(os.Stderr, "⚠️ [Gmail Watcher %s] Failed to submit email turn: %v\n", w.account.Alias, err)
		return
	}

	// Drain turn stream asynchronously to prevent blocking the gateway pipeline
	go func() {
		defer cancel()
		for range eventCh {
		}
	}()
}

func (w *AccountWatcher) markSeen(id string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()

	if _, exists := w.seenIDs[id]; exists {
		return false
	}

	w.seenIDs[id] = time.Now()
	w.seenOrder = append(w.seenOrder, id)

	if w.config.SeenCacheLimit > 0 && len(w.seenOrder) > w.config.SeenCacheLimit {
		oldest := w.seenOrder[0]
		w.seenOrder = w.seenOrder[1:]
		delete(w.seenIDs, oldest)
	}

	return true
}

func (w *AccountWatcher) setStatus(status WatcherStatus) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.status = status
}

func (w *AccountWatcher) authAccount() string {
	if email := strings.TrimSpace(w.account.Email); email != "" {
		return email
	}
	return strings.TrimSpace(w.account.Alias)
}

func (w *AccountWatcher) accountCandidates() []string {
	var candidates []string
	if email := strings.TrimSpace(w.account.Email); email != "" {
		candidates = append(candidates, email)
	}
	if alias := strings.TrimSpace(w.account.Alias); alias != "" && !strings.EqualFold(alias, strings.TrimSpace(w.account.Email)) {
		candidates = append(candidates, alias)
	}
	return candidates
}

func (w *AccountWatcher) setResolvedAccount(account string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.resolvedAccount = account
}

func (w *AccountWatcher) getResolvedAccount() string {
	w.mu.RLock()
	resolved := w.resolvedAccount
	w.mu.RUnlock()
	if resolved != "" {
		return resolved
	}
	return w.authAccount()
}

func (w *AccountWatcher) getHistoryID() string {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.historyID
}

func (w *AccountWatcher) setHistoryID(id string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.historyID = id
}

func (w *AccountWatcher) isBaselineSeeded() bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.baselineSeeded
}

func (w *AccountWatcher) setBaselineSeeded(seeded bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.baselineSeeded = seeded
}

// resolveAccessToken mirrors the productivity agent's GoogleClient auth flow:
// it prefers the full email address (falling back to alias) and runs VerifyAccount
// when supported by the TokenProvider before fetching the access token.
func (w *AccountWatcher) resolveAccessToken(ctx context.Context) (string, string, error) {
	if w.deps.Tokens == nil {
		return "", "", fmt.Errorf("token provider is not configured")
	}

	verifier, canVerify := w.deps.Tokens.(AccountVerifier)
	var firstErr error

	for _, candidate := range w.accountCandidates() {
		if canVerify {
			if _, err := verifier.VerifyAccount(ctx, candidate); err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
		}

		token, err := w.deps.Tokens.GetAccessToken(ctx, candidate)
		if err == nil {
			return candidate, token, nil
		}
		if firstErr == nil {
			firstErr = err
		}
	}

	if firstErr == nil {
		firstErr = fmt.Errorf("no account identifier configured")
	}
	return "", "", firstErr
}

func minDuration(a, b time.Duration) time.Duration {
	if a < b {
		return a
	}
	return b
}
