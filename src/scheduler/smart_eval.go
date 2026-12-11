package scheduler

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

const defaultDeferDelay = 5 * time.Minute

// SmartDecision summarizes whether a smart schedule or routine can fire now.
type SmartDecision struct {
	Allow      bool      `json:"allow"`
	Reason     string    `json:"reason,omitempty"`
	DeferUntil time.Time `json:"defer_until,omitempty"`
}

// EvaluateSmartConditions checks weekday, quiet hours, active windows, cooldowns, and desktop state.
func EvaluateSmartConditions(item ScheduledItem, now time.Time, state DesktopState) SmartDecision {
	if item.Smart == nil {
		return SmartDecision{Allow: true}
	}

	loc, err := ResolveLocation(item.Timezone)
	if err != nil {
		loc = time.UTC
	}
	localNow := now.In(loc)
	cond := item.Smart

	if decision := checkAllowedWeekdays(cond, localNow); !decision.Allow {
		return applyMaxDeferCap(decision, localNow, cond.MaxDeferMinutes)
	}
	if decision := checkQuietHours(cond, localNow); !decision.Allow {
		return applyMaxDeferCap(decision, localNow, cond.MaxDeferMinutes)
	}
	if decision := checkActiveWindow(cond, localNow); !decision.Allow {
		return applyMaxDeferCap(decision, localNow, cond.MaxDeferMinutes)
	}
	if decision := checkCooldown(cond, item.LastRunAt, localNow); !decision.Allow {
		return applyMaxDeferCap(decision, localNow, cond.MaxDeferMinutes)
	}
	if decision := checkDesktopState(cond, localNow, state); !decision.Allow {
		return applyMaxDeferCap(decision, localNow, cond.MaxDeferMinutes)
	}

	return SmartDecision{Allow: true}
}

func checkAllowedWeekdays(cond *SmartCondition, localNow time.Time) SmartDecision {
	if len(cond.AllowedWeekdays) == 0 {
		return SmartDecision{Allow: true}
	}
	today := int(localNow.Weekday())
	for _, wd := range cond.AllowedWeekdays {
		normalized := wd
		if normalized == 7 {
			normalized = 0
		}
		if normalized == today {
			return SmartDecision{Allow: true}
		}
	}
	nextDay := time.Date(localNow.Year(), localNow.Month(), localNow.Day()+1, 0, 1, 0, 0, localNow.Location())
	return SmartDecision{
		Allow:      false,
		Reason:     fmt.Sprintf("weekday %s not in allowed_weekdays", localNow.Weekday()),
		DeferUntil: nextDay.UTC(),
	}
}

func checkQuietHours(cond *SmartCondition, localNow time.Time) SmartDecision {
	if cond.QuietHoursStart == "" || cond.QuietHoursEnd == "" {
		return SmartDecision{Allow: true}
	}
	inQuiet, err := IsWithinClockWindow(localNow, cond.QuietHoursStart, cond.QuietHoursEnd)
	if err != nil || !inQuiet {
		return SmartDecision{Allow: true}
	}
	endAt, err := NextClockWindowEnd(localNow, cond.QuietHoursStart, cond.QuietHoursEnd)
	if err != nil {
		endAt = localNow.Add(defaultDeferDelay)
	}
	return SmartDecision{
		Allow:      false,
		Reason:     fmt.Sprintf("within quiet hours (%s-%s)", cond.QuietHoursStart, cond.QuietHoursEnd),
		DeferUntil: endAt.UTC(),
	}
}

func checkActiveWindow(cond *SmartCondition, localNow time.Time) SmartDecision {
	if cond.ActiveWindowStart == "" || cond.ActiveWindowEnd == "" {
		return SmartDecision{Allow: true}
	}
	inActive, err := IsWithinClockWindow(localNow, cond.ActiveWindowStart, cond.ActiveWindowEnd)
	if err != nil || inActive {
		return SmartDecision{Allow: true}
	}
	nextStart, err := NextClockWindowEnd(localNow, cond.ActiveWindowEnd, cond.ActiveWindowStart)
	if err != nil {
		nextStart = localNow.Add(defaultDeferDelay)
	}
	return SmartDecision{
		Allow:      false,
		Reason:     fmt.Sprintf("outside active window (%s-%s)", cond.ActiveWindowStart, cond.ActiveWindowEnd),
		DeferUntil: nextStart.UTC(),
	}
}

func checkCooldown(cond *SmartCondition, lastRunAt *time.Time, localNow time.Time) SmartDecision {
	if cond.CooldownMinutes <= 0 || lastRunAt == nil || lastRunAt.IsZero() {
		return SmartDecision{Allow: true}
	}
	cooldownEnd := lastRunAt.Add(time.Duration(cond.CooldownMinutes) * time.Minute)
	if !localNow.Before(cooldownEnd) {
		return SmartDecision{Allow: true}
	}
	return SmartDecision{
		Allow:      false,
		Reason:     fmt.Sprintf("cooldown active (%dm)", cond.CooldownMinutes),
		DeferUntil: cooldownEnd.UTC(),
	}
}

func checkDesktopState(cond *SmartCondition, localNow time.Time, state DesktopState) SmartDecision {
	if cond.DeferWhenLocked && state.ScreenLocked {
		return SmartDecision{
			Allow:      false,
			Reason:     "screen is locked",
			DeferUntil: localNow.Add(defaultDeferDelay).UTC(),
		}
	}
	if cond.DeferWhenFullscreen && state.Fullscreen {
		detail := "active window is fullscreen"
		if state.ActiveClass != "" {
			detail = fmt.Sprintf("fullscreen app active (%s)", state.ActiveClass)
		}
		return SmartDecision{
			Allow:      false,
			Reason:     detail,
			DeferUntil: localNow.Add(defaultDeferDelay).UTC(),
		}
	}
	return SmartDecision{Allow: true}
}

func applyMaxDeferCap(decision SmartDecision, localNow time.Time, maxDeferMin int) SmartDecision {
	if decision.Allow || maxDeferMin <= 0 {
		return decision
	}
	capTime := localNow.Add(time.Duration(maxDeferMin) * time.Minute).UTC()
	if decision.DeferUntil.IsZero() || decision.DeferUntil.After(capTime) {
		decision.DeferUntil = capTime
	}
	return decision
}

// HyprlandDesktopProbe inspects Hyprland active window fullscreen state and lock-screen processes.
type HyprlandDesktopProbe struct{}

// NewHyprlandDesktopProbe constructs a DesktopContextProbe for Linux/Wayland/Hyprland hosts.
func NewHyprlandDesktopProbe() *HyprlandDesktopProbe {
	return &HyprlandDesktopProbe{}
}

// InspectDesktopState returns current fullscreen and screen-lock indicators, failing open when unavailable.
func (p *HyprlandDesktopProbe) InspectDesktopState(ctx context.Context) DesktopState {
	probeCtx, cancel := context.WithTimeout(ctx, 750*time.Millisecond)
	defer cancel()

	fullscreen, activeClass := queryHyprlandFullscreen(probeCtx)
	locked := queryScreenLocked(probeCtx)
	return DesktopState{
		Fullscreen:   fullscreen,
		ScreenLocked: locked,
		ActiveClass:  activeClass,
	}
}

func queryHyprlandFullscreen(ctx context.Context) (bool, string) {
	if _, err := exec.LookPath("hyprctl"); err != nil {
		return false, ""
	}
	out, err := exec.CommandContext(ctx, "hyprctl", "activewindow", "-j").Output()
	if err != nil || len(out) == 0 {
		return false, ""
	}
	var payload struct {
		Class      string      `json:"class"`
		Fullscreen interface{} `json:"fullscreen"`
	}
	if err := json.Unmarshal(out, &payload); err != nil {
		return false, ""
	}
	return isFullscreenValue(payload.Fullscreen), strings.TrimSpace(payload.Class)
}

func isFullscreenValue(raw interface{}) bool {
	switch v := raw.(type) {
	case bool:
		return v
	case float64:
		return v > 0
	default:
		return false
	}
}

func queryScreenLocked(ctx context.Context) bool {
	for _, lockBin := range []string{"hyprlock", "swaylock", "gtklock"} {
		if err := exec.CommandContext(ctx, "pgrep", "-x", lockBin).Run(); err == nil {
			return true
		}
	}
	return false
}
