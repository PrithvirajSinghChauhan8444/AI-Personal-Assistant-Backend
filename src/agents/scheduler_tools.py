"""Shared Go-native OS notification and scheduler tool definitions for specialist agents."""

from typing import List

from src.agents.contracts import ToolDefinition, ToolExecutionDomain


NOTIFY_TOOLS: List[ToolDefinition] = [
    ToolDefinition(
        name="sys_notify",
        category="notify",
        description="Sends a native OS desktop toast notification with configurable urgency, duration, and optional chime.",
        risk="LOW",
        execution_domain=ToolExecutionDomain.GO_NATIVE,
        prompt_usage_tip="Use sys_notify to alert the user via a cross-platform native desktop toast notification.",
        parameters={
            "type": "object",
            "properties": {
                "title": {"type": "string", "description": "Notification title"},
                "body": {"type": "string", "description": "Notification body message"},
                "message": {"type": "string", "description": "Alias for body"},
                "urgency": {"type": "string", "enum": ["low", "normal", "critical"], "default": "normal"},
                "duration_ms": {"type": "integer", "description": "Display duration in milliseconds (default: 5000)"},
                "icon": {"type": "string", "description": "Optional freedesktop icon name or path"},
                "play_chime": {"type": "boolean", "description": "Play an audible chime alongside the toast", "default": False},
                "chime_kind": {"type": "string", "enum": ["toast", "alarm"], "default": "toast"},
            },
        },
    ),
    ToolDefinition(
        name="sys_alarm_ring",
        category="notify",
        description="Rings an immediate OS alarm alert with a critical desktop toast, audible chime, and optional spoken TTS message.",
        risk="LOW",
        execution_domain=ToolExecutionDomain.GO_NATIVE,
        prompt_usage_tip="Use sys_alarm_ring to trigger an immediate audible and visual alarm alert.",
        parameters={
            "type": "object",
            "properties": {
                "label": {"type": "string", "description": "Short alarm label (e.g. 'Standup Meeting')"},
                "message": {"type": "string", "description": "Alarm details shown in the notification"},
                "speak_text": {"type": "string", "description": "Optional custom text to speak aloud via TTS"},
                "sound_enabled": {"type": "boolean", "description": "Play alarm chime (default: true)", "default": True},
                "speak_enabled": {"type": "boolean", "description": "Speak alert aloud via local TTS (default: false)", "default": False},
                "repeat_chimes": {"type": "integer", "description": "Number of alarm chime repetitions (1-5, default: 2)"},
            },
            "required": ["label"],
        },
    ),
]


SCHEDULER_TOOLS: List[ToolDefinition] = [
    ToolDefinition(
        name="schedule_create",
        category="scheduler",
        description="Creates a persistent alarm, one-shot/recurring schedule, smart schedule, or multi-step smart routine (or activates a built-in preset).",
        risk="MEDIUM",
        execution_domain=ToolExecutionDomain.GO_NATIVE,
        prompt_usage_tip="Use schedule_create to set alarms, reminders, recurring cron tasks, smart schedules, or built-in presets. Call sys_get_time first when resolving relative times.",
        parameters={
            "type": "object",
            "properties": {
                "name": {"type": "string", "description": "Human-readable name (optional if preset_id is provided)"},
                "description": {"type": "string", "description": "Details or reminder message"},
                "kind": {"type": "string", "enum": ["alarm", "schedule", "smart_schedule", "smart_routine"], "default": "schedule"},
                "preset_id": {"type": "string", "description": "Built-in preset ID (morning_briefing, assignment_radar, inbox_digest, evening_summary, break_coach)"},
                "schedule_expr": {"type": "string", "description": "5-field cron (e.g. '0 8 * * 1-5'), @hourly, @daily, @weekdays, @weekends, or @every 30m"},
                "run_at": {"type": "string", "description": "One-shot trigger time in RFC3339, 'YYYY-MM-DD HH:MM', 'HH:MM', or relative '+30s' / '+15m'"},
                "in_seconds": {"type": "integer", "description": "Convenience offset in seconds from now for short one-shot alarms or reminders (e.g. 30)"},
                "in_minutes": {"type": "integer", "description": "Convenience offset in minutes from now for one-shot alarms or reminders"},
                "timezone": {"type": "string", "description": "IANA timezone (e.g. 'Asia/Kolkata', 'UTC')"},
                "one_shot": {"type": "boolean", "description": "Whether the item runs once and completes"},
                "snooze_minutes": {"type": "integer", "description": "Default snooze duration in minutes for alarms (default: 5)"},
                "speak_text": {"type": "string", "description": "Optional text to speak aloud when alarm rings"},
                "sound_enabled": {"type": "boolean", "description": "Play chime on notification/alarm (default: true)"},
                "speak_enabled": {"type": "boolean", "description": "Speak alert aloud via local TTS (default: false)"},
                "prompt": {"type": "string", "description": "Autonomous agent prompt to run when triggered"},
                "target_agent": {"type": "string", "description": "Optional target worker (e.g. 'productivity', 'system', 'research', or 'auto')"},
                "notify_mode": {"type": "string", "enum": ["always", "on_change", "on_error", "never"], "default": "always"},
                "smart": {
                    "type": "object",
                    "description": "Smart deferral conditions (quiet hours, active window, weekdays, fullscreen/lock deferral, cooldown)",
                    "properties": {
                        "quiet_hours_start": {"type": "string"},
                        "quiet_hours_end": {"type": "string"},
                        "active_window_start": {"type": "string"},
                        "active_window_end": {"type": "string"},
                        "allowed_weekdays": {"type": "array", "items": {"type": "integer"}},
                        "defer_when_fullscreen": {"type": "boolean"},
                        "defer_when_locked": {"type": "boolean"},
                        "cooldown_minutes": {"type": "integer"},
                        "max_defer_minutes": {"type": "integer"},
                    },
                },
                "steps": {
                    "type": "array",
                    "description": "Ordered steps for smart_routine (prompt, toast, alarm)",
                    "items": {
                        "type": "object",
                        "properties": {
                            "type": {"type": "string", "enum": ["prompt", "toast", "alarm"]},
                            "title": {"type": "string"},
                            "message": {"type": "string"},
                            "prompt": {"type": "string"},
                            "target_agent": {"type": "string"},
                            "speak": {"type": "boolean"},
                            "play_chime": {"type": "boolean"},
                        },
                        "required": ["type"],
                    },
                },
            },
        },
    ),
    ToolDefinition(
        name="schedule_list",
        category="scheduler",
        description="Lists scheduled alarms, cron tasks, smart schedules, and smart routines along with scheduler daemon stats.",
        risk="LOW",
        execution_domain=ToolExecutionDomain.GO_NATIVE,
        prompt_usage_tip="Use schedule_list to inspect existing alarms, schedules, IDs, and next trigger times before modifying or deleting them.",
        parameters={
            "type": "object",
            "properties": {
                "kind": {"type": "string", "enum": ["alarm", "schedule", "smart_schedule", "smart_routine"], "description": "Optional kind filter; omit to list all"},
                "status": {"type": "string", "enum": ["active", "paused", "ringing", "snoozed", "completed", "disabled"], "description": "Optional status filter; omit to list all"},
            },
        },
    ),
    ToolDefinition(
        name="schedule_update",
        category="scheduler",
        description="Updates an existing alarm, schedule, smart schedule, or routine (pause/resume, reschedule, edit prompt or smart conditions).",
        risk="MEDIUM",
        execution_domain=ToolExecutionDomain.GO_NATIVE,
        prompt_usage_tip="Use schedule_update to pause, resume, reschedule, or modify an existing scheduled item by ID.",
        parameters={
            "type": "object",
            "properties": {
                "id": {"type": "string", "description": "Scheduled item ID"},
                "name": {"type": "string"},
                "description": {"type": "string"},
                "status": {"type": "string", "enum": ["active", "paused", "disabled"]},
                "schedule_expr": {"type": "string"},
                "run_at": {"type": "string"},
                "timezone": {"type": "string"},
                "snooze_minutes": {"type": "integer"},
                "speak_text": {"type": "string"},
                "sound_enabled": {"type": "boolean"},
                "speak_enabled": {"type": "boolean"},
                "prompt": {"type": "string"},
                "target_agent": {"type": "string"},
                "notify_mode": {"type": "string", "enum": ["always", "on_change", "on_error", "never"]},
                "smart": {"type": "object"},
            },
            "required": ["id"],
        },
    ),
    ToolDefinition(
        name="schedule_delete",
        category="scheduler",
        description="Deletes a scheduled alarm, schedule, or routine by ID.",
        risk="MEDIUM",
        execution_domain=ToolExecutionDomain.GO_NATIVE,
        prompt_usage_tip="Use schedule_delete to permanently remove an alarm or schedule.",
        parameters={
            "type": "object",
            "properties": {
                "id": {"type": "string", "description": "Scheduled item ID to delete"},
            },
            "required": ["id"],
        },
    ),
    ToolDefinition(
        name="schedule_trigger_now",
        category="scheduler",
        description="Executes an alarm, schedule, or smart routine immediately without waiting for its next scheduled run.",
        risk="MEDIUM",
        execution_domain=ToolExecutionDomain.GO_NATIVE,
        prompt_usage_tip="Use schedule_trigger_now to test or manually run a schedule or routine on demand.",
        parameters={
            "type": "object",
            "properties": {
                "id": {"type": "string", "description": "Scheduled item ID to run immediately"},
            },
            "required": ["id"],
        },
    ),
    ToolDefinition(
        name="schedule_snooze",
        category="scheduler",
        description="Snoozes a ringing or active alarm for a given number of minutes.",
        risk="LOW",
        execution_domain=ToolExecutionDomain.GO_NATIVE,
        prompt_usage_tip="Use schedule_snooze when the user asks to snooze a ringing alarm.",
        parameters={
            "type": "object",
            "properties": {
                "id": {"type": "string", "description": "Alarm ID to snooze"},
                "minutes": {"type": "integer", "description": "Snooze duration in minutes (default: alarm's snooze_minutes or 5)"},
            },
            "required": ["id"],
        },
    ),
    ToolDefinition(
        name="schedule_dismiss",
        category="scheduler",
        description="Dismisses a ringing or snoozed alarm (marks one-shot alarms completed or advances recurring alarms).",
        risk="LOW",
        execution_domain=ToolExecutionDomain.GO_NATIVE,
        prompt_usage_tip="Use schedule_dismiss when the user asks to stop or dismiss a ringing alarm.",
        parameters={
            "type": "object",
            "properties": {
                "id": {"type": "string", "description": "Alarm ID to dismiss"},
            },
            "required": ["id"],
        },
    ),
    ToolDefinition(
        name="schedule_history",
        category="scheduler",
        description="Retrieves execution history for scheduled items, including run status, deferrals, and output summaries.",
        risk="LOW",
        execution_domain=ToolExecutionDomain.GO_NATIVE,
        prompt_usage_tip="Use schedule_history to inspect past runs, deferrals, or errors.",
        parameters={
            "type": "object",
            "properties": {
                "item_id": {"type": "string", "description": "Optional scheduled item ID to filter history"},
                "limit": {"type": "integer", "description": "Maximum history records to return (default: 20)", "default": 20},
            },
        },
    ),
    ToolDefinition(
        name="schedule_presets",
        category="scheduler",
        description="Lists built-in smart routine and schedule presets (morning_briefing, assignment_radar, inbox_digest, evening_summary, break_coach).",
        risk="LOW",
        execution_domain=ToolExecutionDomain.GO_NATIVE,
        prompt_usage_tip="Call schedule_presets to inspect ready-made routine IDs before calling schedule_create with preset_id.",
        parameters={"type": "object", "properties": {}},
    ),
]


NOTIFY_AND_SCHEDULER_TOOLS: List[ToolDefinition] = NOTIFY_TOOLS + SCHEDULER_TOOLS
