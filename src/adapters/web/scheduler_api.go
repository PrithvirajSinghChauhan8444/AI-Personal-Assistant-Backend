package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"assistant/src/adapters/cli"
	"assistant/src/notify"
	"assistant/src/scheduler"
)

// NotifyService exposes OS desktop notification and alarm alert dispatch to the web adapter.
type NotifyService interface {
	SendToast(ctx context.Context, req notify.ToastRequest) (notify.ToastResult, error)
	TriggerAlarm(ctx context.Context, req notify.AlarmAlertRequest) (notify.AlarmAlertResult, error)
}

// ScheduleService exposes scheduling, alarm, and smart routine operations to the web adapter.
type ScheduleService interface {
	Create(ctx context.Context, input scheduler.CreateItemInput) (*scheduler.ScheduledItem, error)
	List(ctx context.Context, filter scheduler.ItemFilter) ([]scheduler.ScheduledItem, error)
	Update(ctx context.Context, id string, patch scheduler.UpdateItemInput) (*scheduler.ScheduledItem, error)
	Delete(ctx context.Context, id string) error
	TriggerNow(ctx context.Context, id string) (*scheduler.RunRecord, error)
	Snooze(ctx context.Context, id string, minutes int) (*scheduler.ScheduledItem, error)
	Dismiss(ctx context.Context, id string) (*scheduler.ScheduledItem, error)
	History(ctx context.Context, itemID string, limit int) ([]scheduler.RunRecord, error)
	Stats(ctx context.Context) (scheduler.SchedulerStats, error)
	Presets() []scheduler.RoutinePreset
}

// DaemonService exposes runtime daemon inspection and lifecycle controls to the web adapter.
type DaemonService = cli.DaemonProvider

// SetNotifyService attaches an OS notification service to the web adapter.
func (a *WebAdapter) SetNotifyService(svc NotifyService) {
	a.notifySvc = svc
}

// SetScheduleService attaches a scheduler service to the web adapter.
func (a *WebAdapter) SetScheduleService(svc ScheduleService) {
	a.scheduleSvc = svc
}

// SetDaemonService attaches a daemon provider to the web adapter.
func (a *WebAdapter) SetDaemonService(svc DaemonService) {
	a.daemonSvc = svc
}

// POST /api/notify - Dispatch an immediate OS toast or test alarm alert.
func (a *WebAdapter) handleNotify(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if a.notifySvc == nil {
		http.Error(w, "notify service not configured", http.StatusServiceUnavailable)
		return
	}

	var payload struct {
		Mode         string         `json:"mode,omitempty"` // "toast" (default) or "alarm"
		Title        string         `json:"title,omitempty"`
		Body         string         `json:"body,omitempty"`
		Message      string         `json:"message,omitempty"`
		Label        string         `json:"label,omitempty"`
		Urgency      notify.Urgency `json:"urgency,omitempty"`
		DurationMs   int            `json:"duration_ms,omitempty"`
		PlayChime    bool           `json:"play_chime,omitempty"`
		SoundEnabled *bool          `json:"sound_enabled,omitempty"`
		SpeakEnabled bool           `json:"speak_enabled,omitempty"`
		SpeakText    string         `json:"speak_text,omitempty"`
		RepeatChimes int            `json:"repeat_chimes,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, fmt.Sprintf("invalid JSON body: %v", err), http.StatusBadRequest)
		return
	}

	if strings.EqualFold(strings.TrimSpace(payload.Mode), "alarm") {
		soundOn := true
		if payload.SoundEnabled != nil {
			soundOn = *payload.SoundEnabled
		}
		res, err := a.notifySvc.TriggerAlarm(r.Context(), notify.AlarmAlertRequest{
			Label:        firstString(payload.Label, payload.Title, "Alarm"),
			Message:      firstString(payload.Message, payload.Body, payload.Label),
			SpeakText:    payload.SpeakText,
			SoundEnabled: soundOn,
			SpeakEnabled: payload.SpeakEnabled,
			RepeatChimes: payload.RepeatChimes,
		})
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, http.StatusOK, res)
		return
	}

	res, err := a.notifySvc.SendToast(r.Context(), notify.ToastRequest{
		Title:      payload.Title,
		Body:       firstString(payload.Body, payload.Message),
		Urgency:    payload.Urgency,
		DurationMs: payload.DurationMs,
		PlayChime:  payload.PlayChime,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// GET/POST/PUT/PATCH/DELETE /api/schedules - Manage scheduled alarms, schedules, and smart routines.
func (a *WebAdapter) handleSchedules(w http.ResponseWriter, r *http.Request) {
	if a.scheduleSvc == nil {
		http.Error(w, "scheduler service not configured", http.StatusServiceUnavailable)
		return
	}

	switch r.Method {
	case http.MethodGet:
		kind := scheduler.ItemKind(strings.TrimSpace(r.URL.Query().Get("kind")))
		status := scheduler.ItemStatus(strings.TrimSpace(r.URL.Query().Get("status")))
		items, err := a.scheduleSvc.List(r.Context(), scheduler.ItemFilter{Kind: kind, Status: status})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		stats, _ := a.scheduleSvc.Stats(r.Context())
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"items":   items,
			"stats":   stats,
			"presets": a.scheduleSvc.Presets(),
		})
	case http.MethodPost:
		var input scheduler.CreateItemInput
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			http.Error(w, fmt.Sprintf("invalid JSON body: %v", err), http.StatusBadRequest)
			return
		}
		created, err := a.scheduleSvc.Create(r.Context(), input)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, http.StatusCreated, created)
	case http.MethodPut, http.MethodPatch:
		var payload struct {
			ID string `json:"id"`
			scheduler.UpdateItemInput
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			http.Error(w, fmt.Sprintf("invalid JSON body: %v", err), http.StatusBadRequest)
			return
		}
		id := firstString(payload.ID, r.URL.Query().Get("id"))
		if id == "" {
			http.Error(w, "id is required", http.StatusBadRequest)
			return
		}
		updated, err := a.scheduleSvc.Update(r.Context(), id, payload.UpdateItemInput)
		if err != nil {
			writeSchedulerErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, updated)
	case http.MethodDelete:
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if id == "" {
			var payload struct {
				ID string `json:"id"`
			}
			_ = json.NewDecoder(r.Body).Decode(&payload)
			id = strings.TrimSpace(payload.ID)
		}
		if id == "" {
			http.Error(w, "id is required", http.StatusBadRequest)
			return
		}
		if err := a.scheduleSvc.Delete(r.Context(), id); err != nil {
			writeSchedulerErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "deleted", "id": id})
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// GET /api/schedules/history - Retrieve scheduler run history.
func (a *WebAdapter) handleScheduleHistory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if a.scheduleSvc == nil {
		http.Error(w, "scheduler service not configured", http.StatusServiceUnavailable)
		return
	}

	itemID := strings.TrimSpace(r.URL.Query().Get("item_id"))
	limit := 25
	if rawLimit := strings.TrimSpace(r.URL.Query().Get("limit")); rawLimit != "" {
		if parsed, err := strconv.Atoi(rawLimit); err == nil && parsed > 0 {
			limit = parsed
		}
	}
	records, err := a.scheduleSvc.History(r.Context(), itemID, limit)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"count":   len(records),
		"history": records,
	})
}

// POST /api/schedules/trigger - Manually trigger a scheduled item immediately.
func (a *WebAdapter) handleScheduleTrigger(w http.ResponseWriter, r *http.Request) {
	id, ok := a.requireScheduleActionID(w, r)
	if !ok {
		return
	}
	rec, err := a.scheduleSvc.TriggerNow(r.Context(), id)
	if err != nil {
		writeSchedulerErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

// POST /api/schedules/snooze - Snooze a ringing or active alarm.
func (a *WebAdapter) handleScheduleSnooze(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if a.scheduleSvc == nil {
		http.Error(w, "scheduler service not configured", http.StatusServiceUnavailable)
		return
	}
	var payload struct {
		ID      string `json:"id"`
		Minutes int    `json:"minutes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, fmt.Sprintf("invalid JSON body: %v", err), http.StatusBadRequest)
		return
	}
	id := firstString(payload.ID, r.URL.Query().Get("id"))
	if id == "" {
		http.Error(w, "id is required", http.StatusBadRequest)
		return
	}
	item, err := a.scheduleSvc.Snooze(r.Context(), id, payload.Minutes)
	if err != nil {
		writeSchedulerErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

// POST /api/schedules/dismiss - Dismiss a ringing or snoozed alarm.
func (a *WebAdapter) handleScheduleDismiss(w http.ResponseWriter, r *http.Request) {
	id, ok := a.requireScheduleActionID(w, r)
	if !ok {
		return
	}
	item, err := a.scheduleSvc.Dismiss(r.Context(), id)
	if err != nil {
		writeSchedulerErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

// GET/POST /api/daemons - Inspect or control managed background daemons.
func (a *WebAdapter) handleDaemons(w http.ResponseWriter, r *http.Request) {
	if a.daemonSvc == nil {
		http.Error(w, "daemon service not configured", http.StatusServiceUnavailable)
		return
	}

	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"daemons": a.daemonSvc.ListDaemons(),
		})
	case http.MethodPost:
		var payload struct {
			Name   string `json:"name"`
			Action string `json:"action"` // start, stop, restart
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			http.Error(w, fmt.Sprintf("invalid JSON body: %v", err), http.StatusBadRequest)
			return
		}
		if strings.TrimSpace(payload.Name) == "" {
			http.Error(w, "name is required", http.StatusBadRequest)
			return
		}
		var err error
		switch strings.ToLower(strings.TrimSpace(payload.Action)) {
		case "start":
			err = a.daemonSvc.StartDaemon(r.Context(), payload.Name)
		case "stop":
			err = a.daemonSvc.StopDaemon(r.Context(), payload.Name)
		case "restart":
			err = a.daemonSvc.RestartDaemon(r.Context(), payload.Name)
		default:
			http.Error(w, "action must be start, stop, or restart", http.StatusBadRequest)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status":  "ok",
			"name":    payload.Name,
			"action":  strings.ToLower(strings.TrimSpace(payload.Action)),
			"daemons": a.daemonSvc.ListDaemons(),
		})
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

func (a *WebAdapter) requireScheduleActionID(w http.ResponseWriter, r *http.Request) (string, bool) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return "", false
	}
	if a.scheduleSvc == nil {
		http.Error(w, "scheduler service not configured", http.StatusServiceUnavailable)
		return "", false
	}
	var payload struct {
		ID string `json:"id"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&payload)
	}
	id := firstString(payload.ID, r.URL.Query().Get("id"))
	if id == "" {
		http.Error(w, "id is required", http.StatusBadRequest)
		return "", false
	}
	return id, true
}

func writeSchedulerErr(w http.ResponseWriter, err error) {
	if errors.Is(err, scheduler.ErrItemNotFound) {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	http.Error(w, err.Error(), http.StatusBadRequest)
}

func writeJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func firstString(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
