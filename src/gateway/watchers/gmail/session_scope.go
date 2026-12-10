package gmail

// DefaultProactiveSessionID is the single dedicated session ID shared across the
// entire Gmail watcher daemon so autonomous email triage never pollutes interactive
// user sessions.
const DefaultProactiveSessionID = "gmail_watcher"

// ProactiveSessionID returns the shared session ID for autonomous Gmail watcher turns.
func (w *AccountWatcher) ProactiveSessionID() string {
	return DefaultProactiveSessionID
}

// ProactiveSessionID returns the shared session ID for all Gmail watcher accounts.
func (m *WatcherManager) ProactiveSessionID() string {
	return DefaultProactiveSessionID
}
