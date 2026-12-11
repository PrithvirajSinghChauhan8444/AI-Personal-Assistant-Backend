package scheduler

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

func buildNewItem(input CreateItemInput, defaultTZ string, now time.Time) (ScheduledItem, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return ScheduledItem{}, fmt.Errorf("%w: name is required", ErrInvalidSchedule)
	}
	kind := input.Kind
	if kind == "" {
		kind = KindSchedule
	}
	if !isValidKind(kind) {
		return ScheduledItem{}, fmt.Errorf("%w: unsupported kind %q", ErrInvalidSchedule, kind)
	}

	tz := strings.TrimSpace(input.Timezone)
	if tz == "" {
		tz = defaultTZ
	}
	if _, err := ResolveLocation(tz); err != nil {
		return ScheduledItem{}, err
	}

	nextRun, oneShot, err := resolveInitialSchedule(input, tz, now)
	if err != nil {
		return ScheduledItem{}, err
	}

	snoozeMin := input.SnoozeMinutes
	if snoozeMin <= 0 {
		snoozeMin = defaultSnoozeMinutes
	}
	soundEnabled := true
	if input.SoundEnabled != nil {
		soundEnabled = *input.SoundEnabled
	}
	speakEnabled := false
	if input.SpeakEnabled != nil {
		speakEnabled = *input.SpeakEnabled
	}
	notifyMode := input.NotifyMode
	if notifyMode == "" {
		notifyMode = NotifyAlways
	}

	return ScheduledItem{
		ID:                  "sch_" + uuid.NewString()[:8],
		Name:                name,
		Description:         strings.TrimSpace(input.Description),
		Kind:                kind,
		Status:              StatusActive,
		ScheduleExpr:        strings.TrimSpace(input.ScheduleExpr),
		RunAt:               input.RunAt,
		Timezone:            tz,
		OneShot:             oneShot,
		SnoozeMinutes:       snoozeMin,
		SpeakText:           strings.TrimSpace(input.SpeakText),
		SoundEnabled:        soundEnabled,
		SpeakEnabled:        speakEnabled,
		Prompt:              strings.TrimSpace(input.Prompt),
		TargetAgent:         strings.TrimSpace(input.TargetAgent),
		AllowedCapabilities: append([]string(nil), input.AllowedCapabilities...),
		NotifyMode:          notifyMode,
		Smart:               input.Smart,
		Steps:               append([]RoutineStep(nil), input.Steps...),
		PresetID:            strings.TrimSpace(input.PresetID),
		NextRunAt:           &nextRun,
		CreatedAt:           now,
		UpdatedAt:           now,
	}, nil
}

func resolveInitialSchedule(input CreateItemInput, tz string, now time.Time) (time.Time, bool, error) {
	expr := strings.TrimSpace(input.ScheduleExpr)
	oneShot := expr == ""
	if input.OneShot != nil {
		oneShot = *input.OneShot
	}

	if input.RunAt != nil && !input.RunAt.IsZero() {
		return input.RunAt.UTC(), oneShot, nil
	}
	if expr == "" {
		return time.Time{}, false, fmt.Errorf("%w: either schedule_expr or run_at is required", ErrInvalidSchedule)
	}
	nextRun, err := ParseAndNextRun(expr, tz, now)
	if err != nil {
		return time.Time{}, false, err
	}
	return nextRun, oneShot, nil
}

func applyItemPatch(item *ScheduledItem, patch UpdateItemInput, now time.Time) error {
	applyPatchMetadata(item, patch)
	applyPatchExecution(item, patch)
	if err := applyPatchTiming(item, patch, now); err != nil {
		return err
	}
	item.UpdatedAt = now
	return nil
}

func applyPatchMetadata(item *ScheduledItem, patch UpdateItemInput) {
	if patch.Name != nil {
		item.Name = strings.TrimSpace(*patch.Name)
	}
	if patch.Description != nil {
		item.Description = strings.TrimSpace(*patch.Description)
	}
	if patch.Status != nil {
		item.Status = *patch.Status
	}
	if patch.SnoozeMinutes != nil && *patch.SnoozeMinutes > 0 {
		item.SnoozeMinutes = *patch.SnoozeMinutes
	}
	if patch.SpeakText != nil {
		item.SpeakText = strings.TrimSpace(*patch.SpeakText)
	}
	if patch.SoundEnabled != nil {
		item.SoundEnabled = *patch.SoundEnabled
	}
	if patch.SpeakEnabled != nil {
		item.SpeakEnabled = *patch.SpeakEnabled
	}
}

func applyPatchExecution(item *ScheduledItem, patch UpdateItemInput) {
	if patch.Prompt != nil {
		item.Prompt = strings.TrimSpace(*patch.Prompt)
	}
	if patch.TargetAgent != nil {
		item.TargetAgent = strings.TrimSpace(*patch.TargetAgent)
	}
	if patch.AllowedCapabilities != nil {
		item.AllowedCapabilities = append([]string(nil), patch.AllowedCapabilities...)
	}
	if patch.NotifyMode != nil {
		item.NotifyMode = *patch.NotifyMode
	}
	if patch.Smart != nil {
		item.Smart = patch.Smart
	}
	if patch.Steps != nil {
		item.Steps = append([]RoutineStep(nil), patch.Steps...)
	}
}

func applyPatchTiming(item *ScheduledItem, patch UpdateItemInput, now time.Time) error {
	if patch.Timezone != nil {
		if _, err := ResolveLocation(*patch.Timezone); err != nil {
			return err
		}
		item.Timezone = strings.TrimSpace(*patch.Timezone)
	}

	recomputeNext := false
	if patch.ScheduleExpr != nil {
		item.ScheduleExpr = strings.TrimSpace(*patch.ScheduleExpr)
		item.OneShot = item.ScheduleExpr == ""
		recomputeNext = item.ScheduleExpr != ""
	}
	if patch.RunAt != nil && !patch.RunAt.IsZero() {
		t := patch.RunAt.UTC()
		item.RunAt = &t
		item.NextRunAt = &t
		recomputeNext = false
	}
	if recomputeNext {
		nextRun, err := ParseAndNextRun(item.ScheduleExpr, item.Timezone, now)
		if err != nil {
			return err
		}
		item.NextRunAt = &nextRun
	}
	return nil
}

func isValidKind(k ItemKind) bool {
	return k == KindAlarm || k == KindSchedule || k == KindSmartSchedule || k == KindSmartRoutine
}
