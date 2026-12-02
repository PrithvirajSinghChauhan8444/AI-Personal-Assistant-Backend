package sys

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
)

type sudoAskpassEnv struct {
	Dir         string
	AskpassPath string
	Delivered   <-chan struct{}
	cleanupOnce sync.Once
	cleanupFn   func()
}

// Cleanup zeroes secret state, unblocks any waiting FIFO writer, and removes the temporary directory.
func (e *sudoAskpassEnv) Cleanup() {
	if e == nil || e.cleanupFn == nil {
		return
	}
	e.cleanupOnce.Do(e.cleanupFn)
}

// ApplyEnv returns a copy of baseEnv with PATH shimmed and SUDO_ASKPASS configured.
func (e *sudoAskpassEnv) ApplyEnv(baseEnv []string) []string {
	if e == nil {
		return baseEnv
	}
	filtered := make([]string, 0, len(baseEnv)+2)
	origPath := ""
	for _, entry := range baseEnv {
		switch {
		case strings.HasPrefix(entry, "PATH="):
			origPath = strings.TrimPrefix(entry, "PATH=")
		case strings.HasPrefix(entry, "SUDO_ASKPASS="):
			continue
		default:
			filtered = append(filtered, entry)
		}
	}
	newPath := e.Dir
	if origPath != "" {
		newPath = e.Dir + string(os.PathListSeparator) + origPath
	}
	return append(filtered, "PATH="+newPath, "SUDO_ASKPASS="+e.AskpassPath)
}

func prepareSudoAskpassEnv(secret string) (*sudoAskpassEnv, error) {
	realSudo, err := exec.LookPath("sudo")
	if err != nil {
		return nil, fmt.Errorf("sudo executable not found: %w", err)
	}

	dir, err := os.MkdirTemp("", "assistant-sudo-*")
	if err != nil {
		return nil, fmt.Errorf("failed to create askpass temp dir: %w", err)
	}

	fifoPath := filepath.Join(dir, "askpass.fifo")
	if err := syscall.Mkfifo(fifoPath, 0600); err != nil {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("failed to create askpass fifo: %w", err)
	}

	askpassPath := filepath.Join(dir, "askpass.sh")
	if err := writeAskpassScript(askpassPath, fifoPath); err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}

	shimPath := filepath.Join(dir, "sudo")
	if err := writeSudoShimScript(shimPath, realSudo); err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}

	secretBuf := append([]byte(secret), '\n')
	var closed atomic.Bool
	deliveredCh := make(chan struct{})
	doneCh := make(chan struct{})

	go serveFifoOnce(fifoPath, secretBuf, &closed, deliveredCh, doneCh)

	return &sudoAskpassEnv{
		Dir:         dir,
		AskpassPath: askpassPath,
		Delivered:   deliveredCh,
		cleanupFn: func() {
			closed.Store(true)
			unblockFifoWriter(fifoPath)
			<-doneCh
			clear(secretBuf)
			_ = os.RemoveAll(dir)
		},
	}, nil
}

func writeAskpassScript(askpassPath, fifoPath string) error {
	script := fmt.Sprintf("#!/bin/sh\nexec cat '%s'\n", shellSingleQuoteEscape(fifoPath))
	if err := os.WriteFile(askpassPath, []byte(script), 0700); err != nil {
		return fmt.Errorf("failed to write askpass helper: %w", err)
	}
	return nil
}

func writeSudoShimScript(shimPath, realSudo string) error {
	escaped := shellSingleQuoteEscape(realSudo)
	script := fmt.Sprintf(`#!/bin/sh
for arg in "$@"; do
  case "$arg" in
    -A|--askpass|-S|--stdin|-n|--non-interactive|-k|-K|-V|--version|-h|--help)
      exec '%s' "$@"
      ;;
  esac
done
exec '%s' -A "$@"
`, escaped, escaped)
	if err := os.WriteFile(shimPath, []byte(script), 0700); err != nil {
		return fmt.Errorf("failed to write sudo shim: %w", err)
	}
	return nil
}

func serveFifoOnce(fifoPath string, secretBuf []byte, closed *atomic.Bool, deliveredCh, doneCh chan struct{}) {
	defer close(doneCh)
	defer clear(secretBuf)

	f, err := os.OpenFile(fifoPath, os.O_WRONLY, 0)
	if err != nil {
		return
	}
	if closed.Load() {
		_ = f.Close()
		return
	}

	_, writeErr := f.Write(secretBuf)
	_ = f.Close()
	// Remove FIFO immediately so a wrong password triggers fast failure on any retry.
	_ = os.Remove(fifoPath)
	if writeErr == nil {
		close(deliveredCh)
	}
}

func unblockFifoWriter(fifoPath string) {
	if r, err := os.OpenFile(fifoPath, os.O_RDONLY|syscall.O_NONBLOCK, 0); err == nil {
		_ = r.Close()
	}
}

func shellSingleQuoteEscape(s string) string {
	return strings.ReplaceAll(s, "'", "'\"'\"'")
}
