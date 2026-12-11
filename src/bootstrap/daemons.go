package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"assistant/src/adapters/cli"
	"assistant/src/bridge/supervisor"
	"assistant/src/gateway/watchers/gmail"
	"assistant/src/scheduler"
)

type daemonLifecycle interface {
	Start(ctx context.Context) error
	Stop() error
}

// DaemonProvider exposes operational status and lifecycle controls for runtime daemons.
type DaemonProvider struct {
	mailWatcher *gmail.WatcherManager
	supervisor  *supervisor.Supervisor
	scheduler   *scheduler.SchedulerDaemon
}

// NewDaemonProvider constructs a cli.DaemonProvider backed by the initialized Stack.
func NewDaemonProvider(stack *Stack) *DaemonProvider {
	if stack == nil {
		return &DaemonProvider{}
	}
	return &DaemonProvider{
		mailWatcher: stack.MailWatcher,
		supervisor:  stack.Supervisor,
		scheduler:   stack.Scheduler,
	}
}

// ListDaemons returns the current operational status of all managed runtime services.
func (p *DaemonProvider) ListDaemons() []cli.DaemonStatus {
	return []cli.DaemonStatus{
		p.mailWatcherStatus(),
		p.schedulerStatus(),
		p.bridgeStatus(),
		{
			Name:   "session-governor",
			State:  "SYNCED",
			Detail: "SQLite WAL session store & timeline",
			Active: true,
		},
		{
			Name:   "priority-queue",
			State:  "ACTIVE",
			Detail: "interactive & autonomous turn queue",
			Active: true,
		},
	}
}

// StartDaemon starts the named managed daemon.
func (p *DaemonProvider) StartDaemon(ctx context.Context, name string) error {
	svc, err := p.resolveService(name)
	if err != nil {
		return err
	}
	return svc.Start(ctx)
}

// StopDaemon stops the named managed daemon.
func (p *DaemonProvider) StopDaemon(_ context.Context, name string) error {
	svc, err := p.resolveService(name)
	if err != nil {
		return err
	}
	return svc.Stop()
}

// RestartDaemon stops and restarts the named managed daemon.
func (p *DaemonProvider) RestartDaemon(ctx context.Context, name string) error {
	svc, err := p.resolveService(name)
	if err != nil {
		return err
	}
	_ = svc.Stop()
	return svc.Start(ctx)
}

func (p *DaemonProvider) resolveService(name string) (daemonLifecycle, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "gmail-watcher", "gmail":
		if p.mailWatcher == nil {
			return nil, errors.New("gmail-watcher is not enabled in this stack")
		}
		return p.mailWatcher, nil
	case "scheduler-daemon", "scheduler":
		if p.scheduler == nil {
			return nil, errors.New("scheduler-daemon is not initialized in this stack")
		}
		return p.scheduler, nil
	case "py-bridge-pipe", "bridge", "python":
		if p.supervisor == nil {
			return nil, errors.New("python bridge is not running (standalone mode)")
		}
		return p.supervisor, nil
	default:
		return nil, fmt.Errorf("daemon %q does not support lifecycle control", name)
	}
}

func (p *DaemonProvider) mailWatcherStatus() cli.DaemonStatus {
	if p.mailWatcher == nil {
		return cli.DaemonStatus{
			Name:   "gmail-watcher",
			State:  "DISABLED",
			Detail: "disabled via config/flag",
		}
	}
	if !p.mailWatcher.Running() {
		return cli.DaemonStatus{
			Name:   "gmail-watcher",
			State:  "STOPPED",
			Detail: "mail supervisor stopped",
		}
	}

	statuses := p.mailWatcher.Status()
	activeCount := 0
	acctDetails := make([]string, 0, len(statuses))
	for acc, st := range statuses {
		if st == gmail.StatusRunning {
			activeCount++
		}
		acctDetails = append(acctDetails, fmt.Sprintf("%s:%s", acc, st))
	}

	return cli.DaemonStatus{
		Name:   "gmail-watcher",
		State:  "RUNNING",
		Detail: fmt.Sprintf("%d account(s) active [%s]", activeCount, strings.Join(acctDetails, ", ")),
		Active: true,
	}
}

func (p *DaemonProvider) bridgeStatus() cli.DaemonStatus {
	if p.supervisor == nil {
		return cli.DaemonStatus{
			Name:   "py-bridge-pipe",
			State:  "STANDALONE",
			Detail: "standalone mode (no python bridge)",
		}
	}
	if p.supervisor.IsRunning() {
		return cli.DaemonStatus{
			Name:   "py-bridge-pipe",
			State:  "RUNNING",
			Detail: "kernel anonymous stdio pipes (fd 3/4)",
			Active: true,
		}
	}
	return cli.DaemonStatus{
		Name:   "py-bridge-pipe",
		State:  "STOPPED",
		Detail: "resident bridge process stopped",
	}
}

// InterceptedEmails returns recent emails intercepted by the background Gmail watcher daemon.
func (p *DaemonProvider) InterceptedEmails() []gmail.InterceptedEmail {
	if p.mailWatcher == nil {
		return nil
	}
	return p.mailWatcher.InterceptedEmails()
}

func (p *DaemonProvider) schedulerStatus() cli.DaemonStatus {
	if p.scheduler == nil {
		return cli.DaemonStatus{
			Name:   "scheduler-daemon",
			State:  "DISABLED",
			Detail: "scheduler not initialized",
		}
	}
	if !p.scheduler.Running() {
		return cli.DaemonStatus{
			Name:   "scheduler-daemon",
			State:  "STOPPED",
			Detail: "background scheduler stopped",
		}
	}
	stats, err := p.scheduler.Stats(context.Background())
	if err != nil {
		return cli.DaemonStatus{
			Name:   "scheduler-daemon",
			State:  "RUNNING",
			Detail: "active (stats unavailable)",
			Active: true,
		}
	}
	return cli.DaemonStatus{
		Name:   "scheduler-daemon",
		State:  "RUNNING",
		Detail: fmt.Sprintf("%d active (%d total, %d ringing, %d runs)", stats.ActiveItems, stats.TotalItems, stats.RingingAlarms, stats.TotalRuns),
		Active: true,
	}
}
