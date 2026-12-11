package notifytools

import (
	"context"
	"fmt"
	"strings"

	"assistant/src/notify"
	"assistant/src/tools"
)

// SysNotifyTool sends a native OS desktop toast notification with optional chime.
type SysNotifyTool struct {
	svc NotifyService
}

// NewSysNotifyTool constructs a sys_notify tool bound to svc.
func NewSysNotifyTool(svc NotifyService) *SysNotifyTool {
	return &SysNotifyTool{svc: svc}
}

func (t *SysNotifyTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:        "sys_notify",
		Category:    "notify",
		Description: "Sends a native OS desktop toast notification with configurable urgency, duration, and optional chime.",
		ParameterSchema: `{
			"type": "object",
			"properties": {
				"title": {"type": "string", "description": "Notification title"},
				"body": {"type": "string", "description": "Notification body message"},
				"message": {"type": "string", "description": "Alias for body"},
				"urgency": {"type": "string", "enum": ["low", "normal", "critical"], "default": "normal"},
				"duration_ms": {"type": "integer", "description": "Display duration in milliseconds (default: 5000)"},
				"icon": {"type": "string", "description": "Optional freedesktop icon name or path"},
				"play_chime": {"type": "boolean", "description": "Play an audible chime alongside the toast", "default": false},
				"chime_kind": {"type": "string", "enum": ["toast", "alarm"], "default": "toast"}
			}
		}`,
		PromptUsageTip:     "Use sys_notify to alert the user via a native desktop notification (cross-platform Linux/macOS/Windows) instead of raw shell notify-send.",
		Risk:               tools.RiskLow,
		RequiredCapability: "notify",
	}
}

func (t *SysNotifyTool) Execute(ctx context.Context, argsJSON string) (*tools.ToolResult, error) {
	if t.svc == nil {
		return toolError("notification service is not initialized"), nil
	}

	var args struct {
		Title      string `json:"title"`
		Body       string `json:"body"`
		Message    string `json:"message"`
		Urgency    string `json:"urgency"`
		DurationMs int    `json:"duration_ms"`
		Icon       string `json:"icon"`
		PlayChime  bool   `json:"play_chime"`
		ChimeKind  string `json:"chime_kind"`
	}
	if errRes := decodeArgs(argsJSON, &args); errRes != nil {
		return errRes, nil
	}

	body := strings.TrimSpace(args.Body)
	if body == "" {
		body = strings.TrimSpace(args.Message)
	}
	urgency := notify.Urgency(strings.ToLower(strings.TrimSpace(args.Urgency)))
	if urgency != "" && urgency != notify.UrgencyLow && urgency != notify.UrgencyNormal && urgency != notify.UrgencyCritical {
		return toolError(fmt.Sprintf("invalid urgency %q: must be low, normal, or critical", args.Urgency)), nil
	}

	res, err := t.svc.SendToast(ctx, notify.ToastRequest{
		Title:      args.Title,
		Body:       body,
		Urgency:    urgency,
		DurationMs: args.DurationMs,
		Icon:       args.Icon,
		PlayChime:  args.PlayChime,
		ChimeKind:  notify.ChimeKind(strings.ToLower(strings.TrimSpace(args.ChimeKind))),
	})
	if err != nil {
		return toolError(fmt.Sprintf("sys_notify failed: %v", err)), nil
	}
	return toolJSON(res)
}

// SysAlarmRingTool triggers an immediate audible & visual alarm alert with optional TTS speech.
type SysAlarmRingTool struct {
	svc NotifyService
}

// NewSysAlarmRingTool constructs a sys_alarm_ring tool bound to svc.
func NewSysAlarmRingTool(svc NotifyService) *SysAlarmRingTool {
	return &SysAlarmRingTool{svc: svc}
}

func (t *SysAlarmRingTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:        "sys_alarm_ring",
		Category:    "notify",
		Description: "Rings an immediate OS alarm alert with a critical desktop toast, audible chime, and optional spoken TTS message.",
		ParameterSchema: `{
			"type": "object",
			"properties": {
				"label": {"type": "string", "description": "Short alarm label (e.g. 'Standup Meeting')"},
				"message": {"type": "string", "description": "Alarm details shown in the notification"},
				"speak_text": {"type": "string", "description": "Optional custom text to speak aloud via TTS"},
				"sound_enabled": {"type": "boolean", "description": "Play alarm chime (default: true)", "default": true},
				"speak_enabled": {"type": "boolean", "description": "Speak alert aloud via local TTS (default: false)", "default": false},
				"repeat_chimes": {"type": "integer", "description": "Number of alarm chime repetitions (1-5, default: 2)"}
			},
			"required": ["label"]
		}`,
		PromptUsageTip:     "Use sys_alarm_ring to trigger an immediate audible + visual alarm alert.",
		Risk:               tools.RiskLow,
		RequiredCapability: "notify",
	}
}

func (t *SysAlarmRingTool) Execute(ctx context.Context, argsJSON string) (*tools.ToolResult, error) {
	if t.svc == nil {
		return toolError("notification service is not initialized"), nil
	}

	var args struct {
		Label        string `json:"label"`
		Message      string `json:"message"`
		SpeakText    string `json:"speak_text"`
		SoundEnabled *bool  `json:"sound_enabled"`
		SpeakEnabled *bool  `json:"speak_enabled"`
		RepeatChimes int    `json:"repeat_chimes"`
	}
	if errRes := decodeArgs(argsJSON, &args); errRes != nil {
		return errRes, nil
	}

	if strings.TrimSpace(args.Label) == "" && strings.TrimSpace(args.Message) == "" {
		return toolError("label or message is required"), nil
	}
	soundOn := true
	if args.SoundEnabled != nil {
		soundOn = *args.SoundEnabled
	}
	speakOn := false
	if args.SpeakEnabled != nil {
		speakOn = *args.SpeakEnabled
	}

	res, err := t.svc.TriggerAlarm(ctx, notify.AlarmAlertRequest{
		Label:        args.Label,
		Message:      args.Message,
		SpeakText:    args.SpeakText,
		SoundEnabled: soundOn,
		SpeakEnabled: speakOn,
		RepeatChimes: args.RepeatChimes,
	})
	if err != nil {
		return toolError(fmt.Sprintf("sys_alarm_ring failed: %v", err)), nil
	}
	return toolJSON(res)
}
