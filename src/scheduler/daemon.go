package scheduler

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

const (
	defaultTickInterval   = 2 * time.Second
	defaultMaxConcurrency = 3
	defaultSnoozeMinutes  = 5
)

// DaemonConfig configures dependencies and runtime parameters for SchedulerDaemon.
type DaemonConfig struct {
	Store           *SQLiteStore
	Notifier        AlertNotifier
	Dispatcher      TurnDispatcher
	Publisher       EventPublisher
	DesktopProbe    DesktopContextProbe
	DefaultTimezone string
	TickInterval    time.Duration
	MaxConcurrent   int
	Clock           func() time.Time
}

// SchedulerDaemon manages background evaluation and execution of alarms, schedules, and smart routines.
type SchedulerDaemon struct {
	cfg      DaemonConfig
	mu       sync.RWMutex
	running  bool
	cancel   context.CancelFunc
	wg       sync.WaitGroup
	sem      chan struct{}
	inFlight map[string]bool
	lastTick *time.Time
}

// NewSchedulerDaemon constructs a SchedulerDaemon with validated defaults.
func NewSchedulerDaemon(cfg DaemonConfig) (*SchedulerDaemon, error) {
	if cfg.Store == nil {
		return nil, errors.New("scheduler SQLiteStore cannot be nil")
	}
	if cfg.TickInterval <= 0 {
		cfg.TickInterval = defaultTickInterval
	}
	if cfg.MaxConcurrent <= 0 {
		cfg.MaxConcurrent = defaultMaxConcurrency
	}
	if strings.TrimSpace(cfg.DefaultTimezone) == "" {
		cfg.DefaultTimezone = "UTC"
	}
	if cfg.DesktopProbe == nil {
		cfg.DesktopProbe = NewHyprlandDesktopProbe()
	}
	if cfg.Clock == nil {
		cfg.Clock = func() time.Time { return time.Now().UTC() }
	}

	return &SchedulerDaemon{
		cfg:      cfg,
		sem:      make(chan struct{}, cfg.MaxConcurrent),
		inFlight: make(map[string]bool),
	}, nil
}

// Start launches the background scheduler loop. Calling Start when already running is a no-op.
func (d *SchedulerDaemon) Start(ctx context.Context) error {
	d.mu.Lock()
	if d.running {
		d.mu.Unlock()
		return nil
	}
	loopCtx, cancel := context.WithCancel(ctx)
	d.cancel = cancel
	d.running = true
	d.mu.Unlock()

	d.wg.Add(1)
	go d.runLoop(loopCtx)
	return nil
}

// Stop halts the background loop and waits for active scheduled executions to finish.
func (d *SchedulerDaemon) Stop() error {
	d.mu.Lock()
	if !d.running {
		d.mu.Unlock()
		return nil
	}
	cancel := d.cancel
	d.running = false
	d.cancel = nil
	d.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	d.wg.Wait()
	return nil
}

// Running reports whether the background scheduler loop is active.
func (d *SchedulerDaemon) Running() bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.running
}

// Presets returns all built-in smart routine and schedule templates.
func (d *SchedulerDaemon) Presets() []RoutinePreset {
	return BuiltinPresets()
}

// Create validates and persists a new alarm, schedule, smart schedule, or smart routine.
func (d *SchedulerDaemon) Create(ctx context.Context, input CreateItemInput) (*ScheduledItem, error) {
	if strings.TrimSpace(input.PresetID) != "" {
		var err error
		input, err = BuildItemFromPreset(input.PresetID, d.cfg.DefaultTimezone, input)
		if err != nil {
			return nil, err
		}
	}

	item, err := buildNewItem(input, d.cfg.DefaultTimezone, d.now())
	if err != nil {
		return nil, err
	}
	if err := d.cfg.Store.CreateItem(ctx, item); err != nil {
		return nil, err
	}
	d.publishEvent(ctx, "SCHEDULE_CREATED", item, "created")
	return &item, nil
}

// Get returns a single scheduled item by ID.
func (d *SchedulerDaemon) Get(ctx context.Context, id string) (*ScheduledItem, error) {
	return d.cfg.Store.GetItem(ctx, strings.TrimSpace(id))
}

// List returns scheduled items matching the optional filter.
func (d *SchedulerDaemon) List(ctx context.Context, filter ItemFilter) ([]ScheduledItem, error) {
	return d.cfg.Store.ListItems(ctx, filter)
}

// Update modifies mutable fields on an existing scheduled item and recomputes its next run time.
func (d *SchedulerDaemon) Update(ctx context.Context, id string, patch UpdateItemInput) (*ScheduledItem, error) {
	item, err := d.cfg.Store.GetItem(ctx, strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}

	if err := applyItemPatch(item, patch, d.now()); err != nil {
		return nil, err
	}
	if err := d.cfg.Store.UpdateItem(ctx, *item); err != nil {
		return nil, err
	}
	d.publishEvent(ctx, "SCHEDULE_UPDATED", *item, "updated")
	return item, nil
}

// Delete removes a scheduled item by ID.
func (d *SchedulerDaemon) Delete(ctx context.Context, id string) error {
	cleanID := strings.TrimSpace(id)
	if err := d.cfg.Store.DeleteItem(ctx, cleanID); err != nil {
		return err
	}
	d.publishEvent(ctx, "SCHEDULE_DELETED", ScheduledItem{ID: cleanID}, "deleted")
	return nil
}

// TriggerNow executes a scheduled item immediately, bypassing smart deferral checks.
func (d *SchedulerDaemon) TriggerNow(ctx context.Context, id string) (*RunRecord, error) {
	item, err := d.cfg.Store.GetItem(ctx, strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}
	rec := d.executeItem(ctx, *item, true)
	return &rec, nil
}

// Snooze silences a ringing or active alarm and schedules a reminder after `minutes`.
func (d *SchedulerDaemon) Snooze(ctx context.Context, id string, minutes int) (*ScheduledItem, error) {
	item, err := d.cfg.Store.GetItem(ctx, strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}
	if minutes <= 0 {
		minutes = item.SnoozeMinutes
	}
	if minutes <= 0 {
		minutes = defaultSnoozeMinutes
	}

	now := d.now()
	until := now.Add(time.Duration(minutes) * time.Minute).UTC()
	item.Status = StatusSnoozed
	item.SnoozedUntil = &until
	item.UpdatedAt = now

	if err := d.cfg.Store.UpdateItem(ctx, *item); err != nil {
		return nil, err
	}
	d.publishEvent(ctx, "ALARM_SNOOZED", *item, fmt.Sprintf("snoozed for %dm", minutes))
	return item, nil
}

// Dismiss clears a ringing or snoozed alarm and either completes it (one-shot) or advances it.
func (d *SchedulerDaemon) Dismiss(ctx context.Context, id string) (*ScheduledItem, error) {
	item, err := d.cfg.Store.GetItem(ctx, strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}

	now := d.now()
	item.SnoozedUntil = nil
	item.UpdatedAt = now
	if item.OneShot || strings.TrimSpace(item.ScheduleExpr) == "" {
		item.Status = StatusCompleted
		item.NextRunAt = nil
	} else {
		nextRun, err := ParseAndNextRun(item.ScheduleExpr, item.Timezone, now)
		if err != nil {
			return nil, err
		}
		item.Status = StatusActive
		item.NextRunAt = &nextRun
	}

	if err := d.cfg.Store.UpdateItem(ctx, *item); err != nil {
		return nil, err
	}
	d.publishEvent(ctx, "ALARM_DISMISSED", *item, "dismissed")
	return item, nil
}

// History returns recent run records across all items or for a single item ID.
func (d *SchedulerDaemon) History(ctx context.Context, itemID string, limit int) ([]RunRecord, error) {
	return d.cfg.Store.ListHistory(ctx, itemID, limit)
}

// Stats returns aggregate counts and daemon runtime state.
func (d *SchedulerDaemon) Stats(ctx context.Context) (SchedulerStats, error) {
	items, err := d.cfg.Store.ListItems(ctx, ItemFilter{})
	if err != nil {
		return SchedulerStats{}, err
	}
	totalRuns, err := d.cfg.Store.CountRuns(ctx)
	if err != nil {
		return SchedulerStats{}, err
	}

	stats := SchedulerStats{
		Running:    d.Running(),
		TotalItems: len(items),
		TotalRuns:  totalRuns,
		ByKind:     make(map[string]int),
	}
	for _, it := range items {
		stats.ByKind[string(it.Kind)]++
		switch it.Status {
		case StatusActive:
			stats.ActiveItems++
		case StatusRinging:
			stats.RingingAlarms++
		case StatusSnoozed:
			stats.SnoozedAlarms++
		}
	}

	d.mu.RLock()
	if d.lastTick != nil {
		t := *d.lastTick
		stats.LastTickAt = &t
	}
	d.mu.RUnlock()
	return stats, nil
}

func (d *SchedulerDaemon) runLoop(ctx context.Context) {
	defer d.wg.Done()

	d.processDueItems(ctx)
	ticker := time.NewTicker(d.cfg.TickInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			d.processDueItems(ctx)
		}
	}
}

func (d *SchedulerDaemon) processDueItems(ctx context.Context) {
	now := d.now()
	d.mu.Lock()
	d.lastTick = &now
	d.mu.Unlock()

	due, err := d.cfg.Store.ListDueItems(ctx, now)
	if err != nil {
		return
	}
	for _, item := range due {
		if ctx.Err() != nil {
			return
		}
		if !d.claimItem(item.ID) {
			continue
		}
		d.dispatchAsync(ctx, item)
	}
}

func (d *SchedulerDaemon) dispatchAsync(ctx context.Context, item ScheduledItem) {
	select {
	case d.sem <- struct{}{}:
	case <-ctx.Done():
		d.releaseItem(item.ID)
		return
	}

	d.wg.Add(1)
	go func(target ScheduledItem) {
		defer d.wg.Done()
		defer func() { <-d.sem }()
		defer d.releaseItem(target.ID)
		d.executeItem(ctx, target, false)
	}(item)
}

func (d *SchedulerDaemon) claimItem(id string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.inFlight[id] {
		return false
	}
	d.inFlight[id] = true
	return true
}

func (d *SchedulerDaemon) releaseItem(id string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.inFlight, id)
}

func (d *SchedulerDaemon) now() time.Time {
	return d.cfg.Clock().UTC()
}
