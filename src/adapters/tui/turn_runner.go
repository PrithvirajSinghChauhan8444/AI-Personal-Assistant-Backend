package tui

import (
	"context"
	"fmt"
	"time"

	"assistant/src/gateway"
)

func (a *TUIAdapter) tryHandleHITLHotkey(ctx context.Context, r rune) bool {
	a.state.mu.Lock()
	pending := a.state.PendingHITL
	emptyInput := len(a.state.InputBuffer) == 0
	if pending == nil || pending.RequiresSecret || !emptyInput {
		a.state.mu.Unlock()
		return false
	}
	var decided bool
	var approved bool
	switch r {
	case 'y', 'Y':
		decided = true
		approved = true
	case 'n', 'N':
		decided = true
		approved = false
	}
	if !decided {
		a.state.mu.Unlock()
		return false
	}
	a.state.PendingHITL = nil
	a.state.mu.Unlock()

	a.submitHITLResponse(ctx, pending, approved, "")
	return true
}

func (a *TUIAdapter) submitHITLResponse(ctx context.Context, pending *gateway.HITLApprovalPrompt, approved bool, secret string) {
	if pending == nil || a.gw == nil {
		return
	}
	verb := "DENIED"
	if approved {
		verb = "APPROVED"
	}
	a.state.AppendLog("APPROVAL", fmt.Sprintf("%s %s", verb, pending.ToolName), !approved)

	go func() {
		err := a.gw.RespondHITL(ctx, gateway.HITLResponse{
			RequestID:   pending.RequestID,
			SessionID:   a.sessionID,
			Approved:    approved,
			Secret:      secret,
			RespondedAt: time.Now().UTC(),
		})
		if err != nil {
			a.state.AppendLog("ERROR", fmt.Sprintf("Failed to submit approval: %v", err), true)
			a.triggerRedraw()
		}
	}()
}

func (a *TUIAdapter) submitTurn(ctx context.Context, prompt string) {
	a.submitTurnForAgent(ctx, prompt, "")
}

func (a *TUIAdapter) submitTurnForAgent(ctx context.Context, prompt string, targetAgentOverride string) {
	if a.gw == nil {
		a.state.AppendMessage(RoleUser, prompt)
		a.state.AppendMessage(RoleError, "Gateway not attached")
		return
	}

	a.state.AppendMessage(RoleUser, prompt)
	a.state.mu.Lock()
	a.state.ResponseScroll = 0
	a.state.IsGenerating = true
	a.state.StatusMessage = "Connecting..."
	activeAgent := a.state.ActiveAgent
	a.state.mu.Unlock()

	turnCtx, cancel := context.WithCancel(ctx)
	a.turnMu.Lock()
	if a.cancelActive != nil {
		a.cancelActive()
	}
	a.cancelActive = cancel
	a.turnMu.Unlock()

	rawReq := gateway.InboundTurnRequest{
		SessionID: a.sessionID,
		Channel:   gateway.ClientTypeCLI,
		Trigger:   gateway.TriggerInteractive,
		Prompt:    prompt,
	}
	if targetAgentOverride != "" {
		rawReq.TargetAgent = targetAgentOverride
	} else if activeAgent != "" && activeAgent != "manager" && activeAgent != "auto" {
		rawReq.TargetAgent = activeAgent
	}

	eventCh, _, err := a.gw.SubmitTurn(turnCtx, rawReq)
	if err != nil {
		cancel()
		a.turnMu.Lock()
		a.cancelActive = nil
		a.turnMu.Unlock()
		a.state.mu.Lock()
		a.state.IsGenerating = false
		a.state.StatusMessage = ""
		a.state.mu.Unlock()

		msg := err.Error()
		if a.gw.IsQuotaExceeded(msg) {
			msg += "\n\nTip: run `/models` and `/agent model manager google:gemini-2.5-flash` to switch models."
		}
		a.state.AppendMessage(RoleError, msg)
		a.state.AppendLog("ERROR", err.Error(), true)
		return
	}

	go func() {
		defer func() {
			cancel()
			a.turnMu.Lock()
			a.cancelActive = nil
			a.turnMu.Unlock()
		}()
		a.consumeTurnStream(turnCtx, eventCh, prompt)
	}()
}

func (a *TUIAdapter) consumeTurnStream(ctx context.Context, eventCh <-chan gateway.OutboundEvent, userPrompt string) {
	var collector gateway.ResponseTextCollector
	var hadTurnErr bool

	for {
		select {
		case <-ctx.Done():
			a.state.mu.Lock()
			a.state.IsGenerating = false
			a.state.PendingHITL = nil
			a.state.StatusMessage = ""
			a.state.mu.Unlock()
			a.triggerRedraw()
			return
		case ev, ok := <-eventCh:
			if !ok {
				a.state.mu.Lock()
				a.state.IsGenerating = false
				a.state.PendingHITL = nil
				a.state.StatusMessage = ""
				a.state.mu.Unlock()
				a.triggerRedraw()

				if !hadTurnErr && a.IsVoiceEnabled() && a.gw != nil {
					if finalText := collector.Text(); finalText != "" {
						go func(origPrompt, text string) {
							meta, speakErr := a.gw.SpeakText(context.Background(), text, gateway.SpeechPlayOptions{
								Summarize:  true,
								UserPrompt: origPrompt,
								Channel:    "tui",
							})
							if speakErr != nil {
								a.state.AppendLog("VOICE-ERR", speakErr.Error(), true)
							} else {
								a.state.AppendLog("VOICE", fmt.Sprintf("Spoke via %s (%s, %.1fs)", meta.Engine, meta.Voice, meta.DurationSeconds), false)
							}
							a.triggerRedraw()
						}(userPrompt, finalText)
					}
				}
				return
			}
			if ev.Type == gateway.EventTurnError {
				hadTurnErr = true
			}
			collector.Process(ev)
			a.demuxer.Process(ev)
			a.triggerRedraw()
		}
	}
}
