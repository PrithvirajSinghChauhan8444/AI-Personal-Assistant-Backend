package notify

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	defaultAppName      = "Personal Assistant"
	defaultToastTimeout = 5000
	alarmToastTimeout   = 15000
)

type execCommandRunner struct{}

func (execCommandRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(errBuf.String())
		if detail == "" {
			detail = strings.TrimSpace(outBuf.String())
		}
		if detail != "" {
			return "", fmt.Errorf("%w: %s", err, detail)
		}
		return "", err
	}
	return strings.TrimSpace(outBuf.String()), nil
}

// Option configures a DesktopNotifier instance.
type Option func(*DesktopNotifier)

// WithAppName sets the default application name shown in desktop notifications.
func WithAppName(name string) Option {
	return func(n *DesktopNotifier) {
		if trimmed := strings.TrimSpace(name); trimmed != "" {
			n.appName = trimmed
		}
	}
}

// WithSoundPlayer overrides the sound player used for notification and alarm chimes.
func WithSoundPlayer(player SoundPlayer) Option {
	return func(n *DesktopNotifier) {
		if player != nil {
			n.soundPlayer = player
		}
	}
}

// WithSpeakFunc attaches an optional local TTS callback for spoken alarm alerts.
func WithSpeakFunc(fn SpeakFunc) Option {
	return func(n *DesktopNotifier) {
		n.speakFunc = fn
	}
}

// WithCommandRunner overrides subprocess execution (primarily for testing).
func WithCommandRunner(runner CommandRunner) Option {
	return func(n *DesktopNotifier) {
		if runner != nil {
			n.runner = runner
		}
	}
}

// WithGOOS overrides the target OS branch (primarily for cross-platform unit tests).
func WithGOOS(goos string) Option {
	return func(n *DesktopNotifier) {
		if trimmed := strings.TrimSpace(goos); trimmed != "" {
			n.goos = trimmed
		}
	}
}

// DesktopNotifier dispatches native OS desktop toasts, alarm chimes, and optional TTS alerts.
type DesktopNotifier struct {
	appName     string
	goos        string
	runner      CommandRunner
	soundPlayer SoundPlayer
	speakFunc   SpeakFunc
}

// NewDesktopNotifier constructs a DesktopNotifier with cross-platform defaults.
func NewDesktopNotifier(opts ...Option) *DesktopNotifier {
	runner := execCommandRunner{}
	n := &DesktopNotifier{
		appName:     defaultAppName,
		goos:        runtime.GOOS,
		runner:      runner,
		soundPlayer: NewDefaultSoundPlayer(runner),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(n)
		}
	}
	return n
}

// SendToast dispatches a native OS desktop toast notification and optional chime.
func (n *DesktopNotifier) SendToast(ctx context.Context, req ToastRequest) (ToastResult, error) {
	normalized, err := normalizeToastRequest(req, n.appName)
	if err != nil {
		return ToastResult{}, err
	}

	dispatchCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	backend, err := n.dispatchToast(dispatchCtx, normalized)
	if err != nil {
		return ToastResult{}, err
	}

	result := ToastResult{
		Delivered:    true,
		Backend:      backend,
		DispatchedAt: time.Now().UTC(),
	}

	if normalized.PlayChime && n.soundPlayer != nil {
		if chimeErr := n.soundPlayer.PlayChime(ctx, normalized.ChimeKind); chimeErr != nil {
			result.Warning = fmt.Sprintf("toast delivered via %s, but chime failed: %v", backend, chimeErr)
		} else {
			result.ChimePlayed = true
		}
	}

	return result, nil
}

// TriggerAlarm dispatches a critical desktop notification, audible chime, and optional spoken alert.
func (n *DesktopNotifier) TriggerAlarm(ctx context.Context, req AlarmAlertRequest) (AlarmAlertResult, error) {
	title := strings.TrimSpace(req.Label)
	if title == "" {
		title = "Alarm"
	}
	body := strings.TrimSpace(req.Message)
	if body == "" {
		body = title
	}

	toastRes, err := n.SendToast(ctx, ToastRequest{
		Title:      "Alarm: " + title,
		Body:       body,
		Urgency:    UrgencyCritical,
		DurationMs: alarmToastTimeout,
		Icon:       "alarm-symbolic",
	})

	result := AlarmAlertResult{Toast: toastRes}
	if err != nil {
		result.Warnings = append(result.Warnings, fmt.Sprintf("desktop toast failed: %v", err))
	}

	if req.SoundEnabled && n.soundPlayer != nil {
		result.ChimePlayed, result.Warnings = n.playAlarmChimes(ctx, req.RepeatChimes, result.Warnings)
	}

	if req.SpeakEnabled {
		spoken, warn := n.speakAlarmMessage(ctx, req, title, body)
		result.Spoken = spoken
		if warn != "" {
			result.Warnings = append(result.Warnings, warn)
		}
	}

	if !result.Toast.Delivered && !result.ChimePlayed && !result.Spoken {
		return result, fmt.Errorf("alarm alert failed on all channels: %s", strings.Join(result.Warnings, "; "))
	}
	return result, nil
}

func (n *DesktopNotifier) playAlarmChimes(ctx context.Context, repeat int, warnings []string) (bool, []string) {
	if repeat <= 0 {
		repeat = 2
	}
	if repeat > 5 {
		repeat = 5
	}
	played := false
	for i := 0; i < repeat; i++ {
		if err := n.soundPlayer.PlayChime(ctx, ChimeAlarm); err != nil {
			warnings = append(warnings, fmt.Sprintf("chime #%d failed: %v", i+1, err))
			break
		}
		played = true
		if i+1 < repeat {
			select {
			case <-ctx.Done():
				return played, warnings
			case <-time.After(150 * time.Millisecond):
			}
		}
	}
	return played, warnings
}

func (n *DesktopNotifier) speakAlarmMessage(ctx context.Context, req AlarmAlertRequest, title, body string) (bool, string) {
	if n.speakFunc == nil {
		return false, "TTS callback is not configured"
	}
	text := strings.TrimSpace(req.SpeakText)
	if text == "" {
		text = fmt.Sprintf("Alarm: %s. %s", title, body)
	}
	if err := n.speakFunc(ctx, text); err != nil {
		return false, fmt.Sprintf("alarm speech failed: %v", err)
	}
	return true, ""
}

func normalizeToastRequest(req ToastRequest, fallbackApp string) (ToastRequest, error) {
	req.Title = strings.TrimSpace(req.Title)
	req.Body = strings.TrimSpace(req.Body)
	if req.Title == "" && req.Body == "" {
		return ToastRequest{}, errors.New("notification title or body is required")
	}
	if req.Title == "" {
		req.Title = fallbackApp
	}
	if req.Body == "" {
		req.Body = req.Title
	}
	if req.AppName == "" {
		req.AppName = fallbackApp
	}
	if req.Urgency == "" {
		req.Urgency = UrgencyNormal
	}
	if req.DurationMs <= 0 {
		req.DurationMs = defaultToastTimeout
	}
	if req.ChimeKind == "" {
		req.ChimeKind = ChimeToast
	}
	return req, nil
}

func (n *DesktopNotifier) dispatchToast(ctx context.Context, req ToastRequest) (string, error) {
	switch n.goos {
	case "darwin":
		return n.dispatchMacToast(ctx, req)
	case "windows":
		return n.dispatchWindowsToast(ctx, req)
	default:
		return n.dispatchLinuxToast(ctx, req)
	}
}

func (n *DesktopNotifier) dispatchLinuxToast(ctx context.Context, req ToastRequest) (string, error) {
	var errs []error

	if backend, err := n.dispatchNotifySend(ctx, req); err == nil {
		return backend, nil
	} else {
		errs = append(errs, err)
	}

	if backend, err := n.dispatchGDBus(ctx, req); err == nil {
		return backend, nil
	} else {
		errs = append(errs, err)
	}

	if backend, err := n.dispatchHyprctl(ctx, req); err == nil {
		return backend, nil
	} else {
		errs = append(errs, err)
	}

	return "", fmt.Errorf("all Linux notification backends failed: %w", errors.Join(errs...))
}

func (n *DesktopNotifier) dispatchNotifySend(ctx context.Context, req ToastRequest) (string, error) {
	args := []string{
		"--app-name", req.AppName,
		"--urgency", string(req.Urgency),
		"--expire-time", strconv.Itoa(req.DurationMs),
	}
	if icon := strings.TrimSpace(req.Icon); icon != "" {
		args = append(args, "--icon", icon)
	}
	args = append(args, req.Title, req.Body)

	if _, err := n.runner.Run(ctx, "notify-send", args...); err != nil {
		return "", fmt.Errorf("notify-send: %w", err)
	}
	return "notify-send", nil
}

func (n *DesktopNotifier) dispatchGDBus(ctx context.Context, req ToastRequest) (string, error) {
	icon := strings.TrimSpace(req.Icon)
	urgencyByte := mapUrgencyByte(req.Urgency)
	hints := fmt.Sprintf("{'urgency': <byte %d>}", urgencyByte)

	args := []string{
		"call", "--session",
		"--dest", "org.freedesktop.Notifications",
		"--object-path", "/org/freedesktop/Notifications",
		"--method", "org.freedesktop.Notifications.Notify",
		req.AppName,
		"0",
		icon,
		req.Title,
		req.Body,
		"[]",
		hints,
		strconv.Itoa(req.DurationMs),
	}
	if _, err := n.runner.Run(ctx, "gdbus", args...); err != nil {
		return "", fmt.Errorf("gdbus: %w", err)
	}
	return "gdbus", nil
}

func (n *DesktopNotifier) dispatchHyprctl(ctx context.Context, req ToastRequest) (string, error) {
	iconCode := "1"
	if req.Urgency == UrgencyCritical {
		iconCode = "3"
	} else if req.Urgency == UrgencyLow {
		iconCode = "2"
	}
	message := fmt.Sprintf("%s: %s", req.Title, req.Body)
	if _, err := n.runner.Run(ctx, "hyprctl", "notify", iconCode, strconv.Itoa(req.DurationMs), "0", message); err != nil {
		return "", fmt.Errorf("hyprctl: %w", err)
	}
	return "hyprctl", nil
}

func (n *DesktopNotifier) dispatchMacToast(ctx context.Context, req ToastRequest) (string, error) {
	script := fmt.Sprintf(
		`display notification %q with title %q`,
		req.Body,
		req.Title,
	)
	if _, err := n.runner.Run(ctx, "osascript", "-e", script); err != nil {
		return "", fmt.Errorf("osascript: %w", err)
	}
	return "osascript", nil
}

func (n *DesktopNotifier) dispatchWindowsToast(ctx context.Context, req ToastRequest) (string, error) {
	script := fmt.Sprintf(
		`Add-Type -AssemblyName System.Windows.Forms; $n = New-Object System.Windows.Forms.NotifyIcon; $n.Icon = [System.Drawing.SystemIcons]::Information; $n.Visible = $true; $n.ShowBalloonTip(%d, '%s', '%s', [System.Windows.Forms.ToolTipIcon]::Info)`,
		req.DurationMs,
		escapeSingleQuotes(req.Title),
		escapeSingleQuotes(req.Body),
	)
	if _, err := n.runner.Run(ctx, "powershell", "-NoProfile", "-Command", script); err != nil {
		return "", fmt.Errorf("powershell: %w", err)
	}
	return "powershell", nil
}

func mapUrgencyByte(urgency Urgency) int {
	switch urgency {
	case UrgencyLow:
		return 0
	case UrgencyCritical:
		return 2
	default:
		return 1
	}
}

func escapeSingleQuotes(raw string) string {
	return strings.ReplaceAll(raw, "'", "''")
}
