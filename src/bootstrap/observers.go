package bootstrap

import (
	"fmt"
	"io"

	"assistant/src/gateway"
)

// AttachSessionLoggers registers persistent session file logging and optional live terminal logging.
// It returns an idempotent close function to flush and close the file logger.
func AttachSessionLoggers(gw *gateway.Gateway, logsDir string, liveLogs bool, out io.Writer) func() {
	if gw == nil {
		return func() {}
	}

	var closeFn = func() {}
	if sessionFileLogger, err := gateway.NewSessionFileLogger(logsDir); err == nil {
		_ = gw.RegisterObserver("session-file-logger", sessionFileLogger)
		closeFn = func() {
			_ = sessionFileLogger.Close()
		}
	}

	if liveLogs && out != nil {
		termLogger := gateway.NewTerminalLogger(out)
		_ = gw.RegisterObserver("terminal-live-logger", termLogger)
		_, _ = fmt.Fprintln(out, "📡 Live server terminal logging enabled.")
	}

	return closeFn
}
