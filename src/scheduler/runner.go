package scheduler

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"assistant/src/notify"
)

func (d *SchedulerDaemon) executeItem(ctx context.Context, item ScheduledItem, manual bool) RunRecord {
	started := d.now()

	if !manual && (item.Kind == KindSmartSchedule || item.Kind == KindSmartRoutine) {
		state := d.cfg.DesktopProbe.InspectDesktopState(ctx)
		decision := EvaluateSmartConditions(item, started, state)
		if !decision.Allow {
			return d.handleDeferred(ctx, item, decision, started)
		}
	}

	sessionID := fmt.Sprintf("scheduler_%s", item.ID)
	output, notified, execErr := d.dispatchByKind(ctx, item, sessionID)

	elapsedMs := d.now().Sub(started).Milliseconds()
	if elapsedMs < 0 {
		elapsedMs = 0
	}

	rec := d.finalizeExecution(ctx, &item, sessionID, output, notified, execErr, elapsedMs)
	_ = d.cfg.Store.UpdateItem(ctx, item)
	_ = d.cfg.Store.RecordRun(ctx, rec)
	d.publishEvent(ctx, "SCHEDULE_EXECUTED", item, string(rec.Status))
	return rec
}

func (d *SchedulerDaemon) handleDeferred(ctx context.Context, item ScheduledItem, decision SmartDecision, now time.Time) RunRecord {
	deferAt := decision.DeferUntil
	if deferAt.IsZero() {
		deferAt = now.Add(defaultDeferDelay)
	}
	item.NextRunAt = &deferAt
	item.SnoozedUntil = nil
	item.DeferredCount++
	item.LastStatus = string(RunStatusDeferred)
	item.UpdatedAt = now
	_ = d.cfg.Store.UpdateItem(ctx, item)

	rec := RunRecord{
		ItemID:      item.ID,
		ItemName:    item.Name,
		Kind:        item.Kind,
		Status:      RunStatusDeferred,
		DeferReason: decision.Reason,
		ExecutedAt:  now,
	}
	_ = d.cfg.Store.RecordRun(ctx, rec)
	d.publishEvent(ctx, "SCHEDULE_DEFERRED", item, decision.Reason)
	return rec
}

func (d *SchedulerDaemon) dispatchByKind(ctx context.Context, item ScheduledItem, sessionID string) (string, bool, error) {
	switch item.Kind {
	case KindAlarm:
		return d.runAlarm(ctx, item)
	case KindSmartRoutine:
		return d.runRoutine(ctx, item, sessionID)
	default:
		return d.runSchedule(ctx, item, sessionID)
	}
}

func (d *SchedulerDaemon) runAlarm(ctx context.Context, item ScheduledItem) (string, bool, error) {
	if d.cfg.Notifier == nil {
		return "alarm triggered (no notifier attached)", false, nil
	}
	msg := strings.TrimSpace(item.Description)
	if msg == "" {
		msg = fmt.Sprintf("Scheduled alarm %q is ringing", item.Name)
	}
	res, err := d.cfg.Notifier.TriggerAlarm(ctx, notify.AlarmAlertRequest{
		AlarmID:      item.ID,
		Label:        item.Name,
		Message:      msg,
		SpeakText:    item.SpeakText,
		SoundEnabled: item.SoundEnabled,
		SpeakEnabled: item.SpeakEnabled,
	})
	if err != nil {
		return "", false, err
	}
	return fmt.Sprintf("alarm rang (toast=%v, chime=%v, spoken=%v)", res.Toast.Delivered, res.ChimePlayed, res.Spoken), true, nil
}

func (d *SchedulerDaemon) runSchedule(ctx context.Context, item ScheduledItem, sessionID string) (string, bool, error) {
	var output string
	if strings.TrimSpace(item.Prompt) != "" {
		if d.cfg.Dispatcher == nil {
			return "", false, fmt.Errorf("cannot dispatch prompt for %q: turn dispatcher unavailable", item.ID)
		}
		res, err := d.cfg.Dispatcher.DispatchTurn(ctx, TurnDispatchRequest{
			SessionID:           sessionID,
			ItemID:              item.ID,
			ItemName:            item.Name,
			TargetAgent:         item.TargetAgent,
			Prompt:              item.Prompt,
			AllowedCapabilities: item.AllowedCapabilities,
		})
		if err != nil {
			return "", false, err
		}
		output = strings.TrimSpace(res.Output)
	} else {
		output = strings.TrimSpace(item.Description)
		if output == "" {
			output = item.Name
		}
	}

	notified := d.maybeNotifyOutput(ctx, item, item.Name, output, item.SoundEnabled, nil)
	return output, notified, nil
}

func (d *SchedulerDaemon) runRoutine(ctx context.Context, item ScheduledItem, sessionID string) (string, bool, error) {
	if len(item.Steps) == 0 {
		return d.runSchedule(ctx, item, sessionID)
	}

	var outputs []string
	lastPromptOutput := ""
	notified := false

	for idx, step := range item.Steps {
		stepType := strings.ToLower(strings.TrimSpace(step.Type))
		switch stepType {
		case "prompt":
			out, err := d.executePromptStep(ctx, item, step, sessionID, idx)
			if err != nil {
				_ = d.maybeNotifyOutput(ctx, item, item.Name+" Error", err.Error(), false, err)
				return strings.Join(outputs, "\n"), notified, err
			}
			lastPromptOutput = out
			if out != "" {
				outputs = append(outputs, out)
			}
		case "toast":
			body := resolveStepBody(step, lastPromptOutput, item.Description)
			title := firstNonEmpty(step.Title, item.Name)
			if d.maybeNotifyOutput(ctx, item, title, body, step.PlayChime, nil) {
				notified = true
			}
		case "alarm":
			if d.cfg.Notifier != nil && shouldNotify(item, lastPromptOutput, nil) {
				body := resolveStepBody(step, lastPromptOutput, item.Description)
				_, err := d.cfg.Notifier.TriggerAlarm(ctx, notify.AlarmAlertRequest{
					AlarmID:      item.ID,
					Label:        firstNonEmpty(step.Title, item.Name),
					Message:      body,
					SoundEnabled: true,
					SpeakEnabled: step.Speak,
				})
				if err == nil {
					notified = true
				}
			}
		}
	}

	if len(outputs) == 0 {
		outputs = append(outputs, lastPromptOutput)
	}
	return strings.TrimSpace(strings.Join(outputs, "\n")), notified, nil
}

func (d *SchedulerDaemon) executePromptStep(
	ctx context.Context,
	item ScheduledItem,
	step RoutineStep,
	sessionID string,
	idx int,
) (string, error) {
	if d.cfg.Dispatcher == nil {
		return "", fmt.Errorf("step %d (%s): turn dispatcher unavailable", idx+1, step.Title)
	}
	prompt := firstNonEmpty(step.Prompt, item.Prompt)
	if prompt == "" {
		return "", fmt.Errorf("step %d (%s): prompt cannot be empty", idx+1, step.Title)
	}
	target := firstNonEmpty(step.TargetAgent, item.TargetAgent)
	res, err := d.cfg.Dispatcher.DispatchTurn(ctx, TurnDispatchRequest{
		SessionID:           sessionID,
		ItemID:              item.ID,
		ItemName:            item.Name,
		TargetAgent:         target,
		Prompt:              prompt,
		AllowedCapabilities: item.AllowedCapabilities,
	})
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(res.Output), nil
}

func (d *SchedulerDaemon) maybeNotifyOutput(
	ctx context.Context,
	item ScheduledItem,
	title, body string,
	playChime bool,
	execErr error,
) bool {
	if d.cfg.Notifier == nil || !shouldNotify(item, body, execErr) {
		return false
	}
	urgency := notify.UrgencyNormal
	if execErr != nil {
		urgency = notify.UrgencyCritical
	}
	_, err := d.cfg.Notifier.SendToast(ctx, notify.ToastRequest{
		Title:     title,
		Body:      truncateText(body, 280),
		Urgency:   urgency,
		PlayChime: playChime,
	})
	return err == nil
}

func (d *SchedulerDaemon) finalizeExecution(
	_ context.Context,
	item *ScheduledItem,
	sessionID string,
	output string,
	notified bool,
	execErr error,
	elapsedMs int64,
) RunRecord {
	now := d.now()
	item.LastRunAt = &now
	item.SnoozedUntil = nil
	item.RunCount++
	item.UpdatedAt = now

	status := RunStatusSuccess
	errMsg := ""
	if execErr != nil {
		status = RunStatusError
		errMsg = execErr.Error()
		item.LastError = errMsg
	} else {
		item.LastError = ""
		if output != "" {
			item.LastOutput = truncateText(output, 1000)
			item.LastOutputHash = hashOutput(output)
		}
	}
	item.LastStatus = string(status)

	if item.Kind == KindAlarm {
		item.Status = StatusRinging
		item.NextRunAt = nil
	} else if item.OneShot || strings.TrimSpace(item.ScheduleExpr) == "" {
		item.Status = StatusCompleted
		item.NextRunAt = nil
	} else if nextRun, err := ParseAndNextRun(item.ScheduleExpr, item.Timezone, now); err == nil {
		item.Status = StatusActive
		item.NextRunAt = &nextRun
	}

	return RunRecord{
		ItemID:        item.ID,
		ItemName:      item.Name,
		Kind:          item.Kind,
		SessionID:     sessionID,
		Status:        status,
		Notified:      notified,
		OutputSummary: truncateText(output, 400),
		ErrorMessage:  errMsg,
		DurationMs:    elapsedMs,
		ExecutedAt:    now,
	}
}

func shouldNotify(item ScheduledItem, output string, execErr error) bool {
	switch item.NotifyMode {
	case NotifyNever:
		return false
	case NotifyOnError:
		return execErr != nil
	case NotifyOnChange:
		if execErr != nil {
			return true
		}
		if strings.TrimSpace(output) == "" {
			return false
		}
		return hashOutput(output) != item.LastOutputHash
	default:
		return true
	}
}

func (d *SchedulerDaemon) publishEvent(ctx context.Context, eventType string, item ScheduledItem, msg string) {
	if d.cfg.Publisher == nil {
		return
	}
	d.cfg.Publisher.PublishSchedulerEvent(ctx, SchedulerEvent{
		Type:      eventType,
		ItemID:    item.ID,
		ItemName:  item.Name,
		Kind:      item.Kind,
		Status:    string(item.Status),
		Message:   msg,
		Timestamp: d.now(),
	})
}

func hashOutput(text string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(text)))
	return hex.EncodeToString(sum[:])
}

func resolveStepBody(step RoutineStep, promptOut, fallback string) string {
	return firstNonEmpty(step.Message, promptOut, fallback, step.Title)
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func truncateText(text string, maxLen int) string {
	trimmed := strings.TrimSpace(text)
	if maxLen <= 0 || len(trimmed) <= maxLen {
		return trimmed
	}
	if maxLen <= 3 {
		return trimmed[:maxLen]
	}
	return trimmed[:maxLen-3] + "..."
}
