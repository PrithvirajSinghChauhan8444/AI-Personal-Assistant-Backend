package bootstrap

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"assistant/src/adapters/web"
	"assistant/src/gateway"
	"assistant/src/notify"
	"assistant/src/scheduler"
	"assistant/src/tools/fs"
)

// NewWebAdapter constructs a WebAdapter wired to the Stack's gateway, notifier, scheduler, and daemons.
func NewWebAdapter(stack *Stack) *web.WebAdapter {
	adapter := web.NewWebAdapter(stack.Gateway)
	if stack.Notifier != nil {
		adapter.SetNotifyService(stack.Notifier)
	}
	if stack.Scheduler != nil {
		adapter.SetScheduleService(stack.Scheduler)
	}
	adapter.SetDaemonService(NewDaemonProvider(stack))
	return adapter
}

type schedulerGatewayAdapter struct {
	gw *gateway.Gateway
}

func newSchedulerGatewayAdapter(gw *gateway.Gateway) *schedulerGatewayAdapter {
	return &schedulerGatewayAdapter{gw: gw}
}

func (a *schedulerGatewayAdapter) DispatchTurn(ctx context.Context, req scheduler.TurnDispatchRequest) (scheduler.TurnDispatchResult, error) {
	if a.gw == nil {
		return scheduler.TurnDispatchResult{}, errors.New("gateway is not initialized")
	}

	turnCtx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()

	inbound := gateway.InboundTurnRequest{
		SessionID:           req.SessionID,
		UserID:              "scheduler:daemon",
		Channel:             gateway.ClientTypeInternal,
		Trigger:             gateway.TriggerAutonomous,
		TargetAgent:         req.TargetAgent,
		AllowedCapabilities: req.AllowedCapabilities,
		Prompt:              req.Prompt,
	}

	eventCh, normalized, err := a.gw.SubmitTurn(turnCtx, inbound)
	if err != nil {
		return scheduler.TurnDispatchResult{}, err
	}

	var answer strings.Builder
	var finalChunk string
	var turnID string
	var turnErr error

	for ev := range eventCh {
		if ev.TurnID != "" {
			turnID = ev.TurnID
		}
		switch ev.Type {
		case gateway.EventTokenChunk:
			answer.WriteString(ev.TextDelta)
		case gateway.EventTurnComplete:
			if ev.TextDelta != "" {
				finalChunk = ev.TextDelta
			}
		case gateway.EventTurnError:
			if ev.Error != "" {
				turnErr = errors.New(ev.Error)
			}
		}
	}

	if turnErr != nil {
		return scheduler.TurnDispatchResult{SessionID: normalized.SessionID, TurnID: turnID}, turnErr
	}

	output := strings.TrimSpace(answer.String())
	if output == "" {
		output = strings.TrimSpace(finalChunk)
	}
	return scheduler.TurnDispatchResult{
		SessionID: normalized.SessionID,
		TurnID:    turnID,
		Output:    output,
	}, nil
}

func (a *schedulerGatewayAdapter) PublishSchedulerEvent(ctx context.Context, ev scheduler.SchedulerEvent) {
	if a.gw == nil || a.gw.ObserverHub() == nil {
		return
	}
	ts := ev.Timestamp
	if ts.IsZero() {
		ts = time.Now().UTC()
	}
	a.gw.ObserverHub().ProcessEvent(ctx, gateway.OutboundEvent{
		SessionID: fmt.Sprintf("scheduler_%s", ev.ItemID),
		Type:      gateway.EventSystemLog,
		Timestamp: ts,
		AgentName: "SchedulerDaemon",
		Log: &gateway.LogEntry{
			Timestamp: ts,
			Severity:  gateway.LogSeverityInfo,
			Component: "scheduler",
			Message:   fmt.Sprintf("[%s] %s (%s): %s", ev.Type, ev.ItemName, ev.Kind, ev.Message),
		},
	})
}

func newAudioSpeakFunc(configDir string) notify.SpeakFunc {
	ttsTool := fs.NewAudioSpeakToolWithConfig(configDir)
	return func(ctx context.Context, text string) error {
		payload, err := json.Marshal(map[string]interface{}{
			"text": text,
			"play": true,
		})
		if err != nil {
			return err
		}
		res, err := ttsTool.Execute(ctx, string(payload))
		if err != nil {
			return err
		}
		if res != nil && res.IsError {
			return errors.New(strings.TrimSpace(res.Stderr))
		}
		return nil
	}
}
