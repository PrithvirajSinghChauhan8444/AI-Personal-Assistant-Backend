package tui

import (
	"context"
	"fmt"
	"strings"

	"assistant/src/skills"
)

func (a *TUIAdapter) executeSkillCommand(ctx context.Context, trimmed string) {
	cmd, ok := skills.ParseCommand(trimmed)
	if !ok {
		a.state.AppendMessage(RoleSystem, "Usage: `/skill:<name> [prompt]` or `/skills` to list available skills.")
		return
	}
	switch cmd.Action {
	case skills.ActionList:
		a.showSkillsList()
	case skills.ActionClear:
		a.clearPinnedSkill()
	case skills.ActionUse:
		a.runOrPinSkill(ctx, cmd.SkillName, cmd.Prompt)
	}
}

func (a *TUIAdapter) refreshSkills() ([]skills.Skill, bool) {
	list, err := skills.Discover()
	if err != nil {
		a.state.AppendMessage(RoleError, "Failed to load skills: "+err.Error())
		a.state.AppendLog("SKILL", "Load error: "+err.Error(), true)
		return nil, false
	}
	if a.engine != nil {
		a.engine.SetSkills(list)
	}
	return list, true
}

func (a *TUIAdapter) showSkillsList() {
	list, ok := a.refreshSkills()
	if !ok {
		return
	}
	if len(list) == 0 {
		a.state.AppendMessage(RoleSystem, "No skills found in configured `search_paths` (`config/skills.json`).")
		return
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf("**Available Skills (%d):**\n", len(list)))
	for _, s := range list {
		b.WriteString(fmt.Sprintf("- `/skill:%s` `[%s]` — %s\n", s.Name, s.Source, s.Description))
	}
	b.WriteString("\nRun `/skill:<name> <prompt>` or `/skill:<name>` to pin a skill for your next message.")
	a.state.AppendMessage(RoleSystem, strings.TrimSpace(b.String()))
}

func (a *TUIAdapter) clearPinnedSkill() {
	a.state.mu.Lock()
	prev := a.state.ActiveSkill
	a.state.ActiveSkill = ""
	a.state.mu.Unlock()
	if prev == "" {
		a.state.AppendMessage(RoleSystem, "No skill is currently pinned.")
		return
	}
	a.state.AppendMessage(RoleSystem, fmt.Sprintf("Unpinned skill `%s`.", prev))
	a.state.AppendLog("SKILL", "Unpinned skill: "+prev, false)
}

func (a *TUIAdapter) runOrPinSkill(ctx context.Context, skillName, prompt string) {
	list, ok := a.refreshSkills()
	if !ok {
		return
	}
	if _, found := skills.Find(list, skillName); !found {
		a.reportMissingSkill(skillName, list)
		return
	}
	if prompt != "" {
		a.state.AppendLog("SKILL", "Running with skill: "+skillName, false)
		a.submitTurn(ctx, skills.FormatDirective(skillName, prompt))
		return
	}
	a.state.mu.Lock()
	a.state.ActiveSkill = skillName
	a.state.mu.Unlock()
	a.state.AppendLog("SKILL", "Pinned skill: "+skillName, false)
	a.state.AppendMessage(
		RoleSystem,
		fmt.Sprintf("Pinned skill `%s` for your next message. Type your prompt now (or `/skill clear` to cancel).", skillName),
	)
}

func (a *TUIAdapter) reportMissingSkill(skillName string, list []skills.Skill) {
	avail := "none"
	if len(list) > 0 {
		names := make([]string, 0, len(list))
		for _, s := range list {
			names = append(names, "`"+s.Name+"`")
		}
		avail = strings.Join(names, ", ")
	}
	a.state.AppendMessage(RoleError, fmt.Sprintf("Skill `%s` not found. Available: %s", skillName, avail))
}
