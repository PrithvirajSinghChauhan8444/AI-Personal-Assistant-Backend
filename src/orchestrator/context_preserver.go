package orchestrator

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"assistant/src/orchestrator/session"
)

const (
	defaultHistoryWindow    = 50
	plannerWindowSize       = 10
	compactTriggerThreshold = 16
	compactKeepRawCount     = 8
	maxSessionSummaryChars  = 2400
	maxSessionTitleRunes    = 60
	maxRecentArtifacts      = 10
)

var artifactPathRegex = regexp.MustCompile(`workspace/artifacts/[a-zA-Z0-9_.\-/]+`)

func deriveSessionTitle(prompt string) string {
	trimmed := strings.TrimSpace(prompt)
	if trimmed == "" {
		return "New Session"
	}
	if idx := strings.IndexAny(trimmed, "\r\n"); idx >= 0 {
		trimmed = strings.TrimSpace(trimmed[:idx])
	}
	trimmed = strings.Join(strings.Fields(trimmed), " ")
	if utf8.RuneCountInString(trimmed) <= maxSessionTitleRunes {
		return trimmed
	}
	runes := []rune(trimmed)
	cut := string(runes[:maxSessionTitleRunes])
	if lastSpace := strings.LastIndex(cut, " "); lastSpace > maxSessionTitleRunes/2 {
		cut = cut[:lastSpace]
	}
	return strings.TrimSpace(cut) + "..."
}

func parseWorkingState(raw string) session.SessionWorkingState {
	if strings.TrimSpace(raw) == "" {
		return session.SessionWorkingState{}
	}
	var ws session.SessionWorkingState
	if err := json.Unmarshal([]byte(raw), &ws); err != nil {
		return session.SessionWorkingState{}
	}
	return ws
}

func encodeWorkingState(ws session.SessionWorkingState) string {
	if ws.WorkingDir == "" &&
		ws.ActiveGoal == "" &&
		len(ws.KeyDecisions) == 0 &&
		len(ws.OpenTasks) == 0 &&
		len(ws.RecentArtifacts) == 0 &&
		len(ws.Metadata) == 0 {
		return ""
	}
	if ws.UpdatedAt.IsZero() {
		ws.UpdatedAt = time.Now().UTC()
	}
	b, err := json.Marshal(ws)
	if err != nil {
		return ""
	}
	return string(b)
}

func mergeWorkingState(existing, patch session.SessionWorkingState) session.SessionWorkingState {
	merged := existing
	if patch.WorkingDir != "" {
		merged.WorkingDir = patch.WorkingDir
	}
	if patch.ActiveGoal != "" {
		merged.ActiveGoal = patch.ActiveGoal
	}
	if len(patch.KeyDecisions) > 0 {
		merged.KeyDecisions = appendUniqueCapped(existing.KeyDecisions, patch.KeyDecisions, 12)
	}
	if patch.OpenTasks != nil {
		merged.OpenTasks = append([]string(nil), patch.OpenTasks...)
	}
	if len(patch.RecentArtifacts) > 0 {
		merged.RecentArtifacts = appendUniqueCapped(existing.RecentArtifacts, patch.RecentArtifacts, maxRecentArtifacts)
	}
	if len(patch.Metadata) > 0 {
		if merged.Metadata == nil {
			merged.Metadata = make(map[string]string, len(patch.Metadata))
		}
		for k, v := range patch.Metadata {
			merged.Metadata[k] = v
		}
	}
	merged.UpdatedAt = time.Now().UTC()
	return merged
}

func appendUniqueCapped(base, extra []string, capLimit int) []string {
	seen := make(map[string]bool, len(base)+len(extra))
	var out []string
	for _, item := range base {
		trimmed := strings.TrimSpace(item)
		if trimmed != "" && !seen[trimmed] {
			seen[trimmed] = true
			out = append(out, trimmed)
		}
	}
	for _, item := range extra {
		trimmed := strings.TrimSpace(item)
		if trimmed != "" && !seen[trimmed] {
			seen[trimmed] = true
			out = append(out, trimmed)
		}
	}
	if capLimit > 0 && len(out) > capLimit {
		out = out[len(out)-capLimit:]
	}
	return out
}

func compactHistoryIfNeeded(ctx context.Context, store session.Store, sess *session.Session) (*session.Session, error) {
	if sess == nil {
		return nil, nil
	}
	uncompacted, err := store.GetSessionHistoryAfter(ctx, sess.SessionID, sess.SummaryUpToID, 200)
	if err != nil {
		return sess, err
	}
	if len(uncompacted) <= compactTriggerThreshold {
		return sess, nil
	}

	cutoff := len(uncompacted) - compactKeepRawCount
	if cutoff <= 0 {
		return sess, nil
	}

	toCompact := uncompacted[:cutoff]
	newSummary := buildCompactedSummary(sess.Summary, toCompact)
	newUpToID := toCompact[len(toCompact)-1].ID

	ws := parseWorkingState(sess.WorkingStateJSON)
	for _, m := range toCompact {
		if m.Role == "user" && strings.TrimSpace(m.Content) != "" {
			ws.ActiveGoal = truncateLine(m.Content, 160)
		}
		if matches := artifactPathRegex.FindAllString(m.Content, -1); len(matches) > 0 {
			ws.RecentArtifacts = appendUniqueCapped(ws.RecentArtifacts, matches, maxRecentArtifacts)
		}
	}
	ws.UpdatedAt = time.Now().UTC()
	wsJSON := encodeWorkingState(ws)

	updated, err := store.UpdateSession(ctx, sess.SessionID, session.SessionPatch{
		Summary:          &newSummary,
		SummaryUpToID:    &newUpToID,
		WorkingStateJSON: &wsJSON,
	})
	if err != nil {
		return sess, err
	}
	return updated, nil
}

func buildCompactedSummary(existing string, msgs []session.ChatMessage) string {
	var lines []string
	if strings.TrimSpace(existing) != "" {
		lines = append(lines, strings.TrimSpace(existing))
	}
	for _, m := range msgs {
		content := truncateLine(m.Content, 180)
		if content == "" {
			continue
		}
		lines = append(lines, fmt.Sprintf("- [%s] %s", m.Role, content))
	}
	joined := strings.Join(lines, "\n")
	if len(joined) <= maxSessionSummaryChars {
		return joined
	}
	// Keep the most recent summary tail while preserving clean line boundaries.
	tail := joined[len(joined)-maxSessionSummaryChars:]
	if nl := strings.Index(tail, "\n"); nl >= 0 && nl+1 < len(tail) {
		tail = tail[nl+1:]
	}
	return tail
}

func truncateLine(s string, maxChars int) string {
	clean := strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
	if len(clean) <= maxChars {
		return clean
	}
	if maxChars <= 3 {
		return clean[:maxChars]
	}
	return clean[:maxChars-3] + "..."
}

func buildHydratedHistory(sess *session.Session, rawHistory []session.ChatMessage) []session.ChatMessage {
	snapshot := formatSessionSnapshot(sess)
	if snapshot == "" {
		return rawHistory
	}

	snapshotMsg := session.ChatMessage{
		SessionID: sess.SessionID,
		Role:      "system",
		AgentName: "SessionContext",
		Content:   snapshot,
		CreatedAt: time.Now().UTC(),
	}

	// Place snapshot right before the planner's trailing 9 raw messages so both the
	// 10-message planner window and full-history workers receive preserved context.
	if len(rawHistory) < plannerWindowSize {
		out := make([]session.ChatMessage, 0, len(rawHistory)+1)
		out = append(out, snapshotMsg)
		out = append(out, rawHistory...)
		return out
	}

	splitIdx := len(rawHistory) - (plannerWindowSize - 1)
	out := make([]session.ChatMessage, 0, len(rawHistory)+1)
	out = append(out, rawHistory[:splitIdx]...)
	out = append(out, snapshotMsg)
	out = append(out, rawHistory[splitIdx:]...)
	return out
}

func formatSessionSnapshot(sess *session.Session) string {
	if sess == nil {
		return ""
	}
	ws := parseWorkingState(sess.WorkingStateJSON)

	var parts []string
	if sess.Title != "" {
		parts = append(parts, fmt.Sprintf("Title: %s", sess.Title))
	}
	if ws.WorkingDir != "" {
		parts = append(parts, fmt.Sprintf("Working Directory: %s", ws.WorkingDir))
	}
	if ws.ActiveGoal != "" {
		parts = append(parts, fmt.Sprintf("Active Goal: %s", ws.ActiveGoal))
	}
	if len(ws.KeyDecisions) > 0 {
		parts = append(parts, "Key Decisions: "+strings.Join(ws.KeyDecisions, "; "))
	}
	if len(ws.OpenTasks) > 0 {
		parts = append(parts, "Open Tasks: "+strings.Join(ws.OpenTasks, "; "))
	}
	if len(ws.RecentArtifacts) > 0 {
		parts = append(parts, "Recent Artifacts: "+strings.Join(ws.RecentArtifacts, ", "))
	}
	if strings.TrimSpace(sess.Summary) != "" {
		parts = append(parts, "Earlier Context Summary:\n"+strings.TrimSpace(sess.Summary))
	}

	if len(parts) == 0 {
		return ""
	}
	return "[PRESERVED SESSION CONTEXT]\n" + strings.Join(parts, "\n")
}

func capturePostTurnState(
	ctx context.Context,
	store session.Store,
	sess *session.Session,
	turnID, prompt, reply string,
) {
	if sess == nil {
		return
	}
	ws := parseWorkingState(sess.WorkingStateJSON)
	if strings.TrimSpace(prompt) != "" {
		ws.ActiveGoal = truncateLine(prompt, 160)
	}
	if artifacts := artifactPathRegex.FindAllString(reply, -1); len(artifacts) > 0 {
		ws.RecentArtifacts = appendUniqueCapped(ws.RecentArtifacts, artifacts, maxRecentArtifacts)
	}
	ws.UpdatedAt = time.Now().UTC()
	wsJSON := encodeWorkingState(ws)

	patch := session.SessionPatch{
		LastTurnID:       &turnID,
		WorkingStateJSON: &wsJSON,
	}
	if updated, err := store.UpdateSession(ctx, sess.SessionID, patch); err == nil && updated != nil {
		sess = updated
	}
	_, _ = compactHistoryIfNeeded(ctx, store, sess)
}
