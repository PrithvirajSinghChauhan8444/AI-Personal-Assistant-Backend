package safety

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"assistant/src/gateway"
	"assistant/src/orchestrator/manifest"
)

// RiskLevel defines the risk tier of a system or external action.
type RiskLevel string

const (
	RiskLow    RiskLevel = "LOW"    // Read-only tools (fs_read, net_fetch, git_status, gmail_list)
	RiskMedium RiskLevel = "MEDIUM" // Modifying non-critical files, draft creation (fs_write, draft)
	RiskHigh   RiskLevel = "HIGH"   // Destructive tools (fs_delete, sys_exec, sys_kill, git_commit)
)

// ToolPolicy defines execution permissions and risk constraints for a single tool.
type ToolPolicy struct {
	ToolName            string    `json:"tool_name"`
	Risk                RiskLevel `json:"risk"`
	RequiresInteractive bool      `json:"requires_interactive"` // If true, forbidden in AUTONOMOUS mode
	RequiredCapability  string    `json:"required_capability"`  // Matches gateway.AllowedCapabilities
}

// EvaluationResult contains the safety verdict for a tool invocation.
type EvaluationResult struct {
	Allowed      bool      `json:"allowed"`
	RequiresHITL bool      `json:"requires_hitl"`
	Risk         RiskLevel `json:"risk"`
	Reason       string    `json:"reason"`
}

// Gatekeeper verifies tool action requests against safety policies and trigger modes.
type Gatekeeper struct {
	policies map[string]ToolPolicy
}

// NewGatekeeper initializes a Gatekeeper populated with default standard tool policies.
func NewGatekeeper() *Gatekeeper {
	gk := &Gatekeeper{
		policies: make(map[string]ToolPolicy),
	}
	gk.registerDefaults()
	return gk
}

// RegisterPolicy registers or overrides a policy for a specific tool.
func (g *Gatekeeper) RegisterPolicy(policy ToolPolicy) {
	g.policies[strings.ToLower(policy.ToolName)] = policy
}

type safetyPolicyConfigFile struct {
	DefaultUnknownToolRisk RiskLevel    `json:"default_unknown_tool_risk"`
	Tools                  []ToolPolicy `json:"tools"`
}

// LoadPoliciesFromFile loads and overrides tool safety policies from a JSON configuration file.
func (g *Gatekeeper) LoadPoliciesFromFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("failed to read policy config %q: %w", path, err)
	}

	var cfg safetyPolicyConfigFile
	if err := json.Unmarshal(data, &cfg); err != nil {
		return fmt.Errorf("failed to parse policy config %q: %w", path, err)
	}

	for _, p := range cfg.Tools {
		g.RegisterPolicy(p)
	}
	return nil
}

// RegisterManifestPolicies registers tool policies and risk levels declared in agent manifests.
func (g *Gatekeeper) RegisterManifestPolicies(manifests []*manifest.AgentManifest) {
	for _, m := range manifests {
		if m.AgentIdentifier != "" {
			g.RegisterPolicy(ToolPolicy{
				ToolName:            strings.ToLower(m.AgentIdentifier),
				Risk:                RiskLow,
				RequiresInteractive: false,
				RequiredCapability:  strings.ToLower(m.AgentIdentifier),
			})
		}
		for _, tool := range m.Tools {
			risk := RiskLevel(strings.ToUpper(tool.Risk))
			if risk != RiskLow && risk != RiskMedium && risk != RiskHigh {
				risk = RiskLow
			}
			g.RegisterPolicy(ToolPolicy{
				ToolName:            strings.ToLower(tool.Name),
				Risk:                risk,
				RequiresInteractive: risk == RiskHigh,
				RequiredCapability:  tool.RequiredCapability,
			})
		}
	}
}

// LoadPoliciesFromManifests loads and registers tool policies from active agent manifests.
func (g *Gatekeeper) LoadPoliciesFromManifests(configPath, agentsDir string) error {
	manifests, err := manifest.LoadActiveManifests(configPath, agentsDir)
	if err != nil {
		return err
	}
	manifestList := make([]*manifest.AgentManifest, 0, len(manifests))
	for _, m := range manifests {
		manifestList = append(manifestList, m)
	}
	g.RegisterManifestPolicies(manifestList)
	return nil
}

// Evaluate evaluates whether a tool is permitted to run under the active session constraints.
func (g *Gatekeeper) Evaluate(toolName string, trigger gateway.TriggerType, allowedCapabilities []string) EvaluationResult {
	canonicalName := strings.ToLower(strings.TrimSpace(toolName))
	policy, found := g.policies[canonicalName]

	// Unknown tools default conservatively to high risk requiring interactive human presence
	if !found {
		policy = ToolPolicy{
			ToolName:            canonicalName,
			Risk:                RiskHigh,
			RequiresInteractive: true,
			RequiredCapability:  "system_exec",
		}
	}

	// Rule 1: Check autonomous mode restriction
	if trigger == gateway.TriggerAutonomous && policy.RequiresInteractive {
		return EvaluationResult{
			Allowed:      false,
			RequiresHITL: false,
			Risk:         policy.Risk,
			Reason:       fmt.Sprintf("tool %q requires interactive user mode and is forbidden in autonomous trigger mode", toolName),
		}
	}

	// Rule 2: Check required capability scope (if capabilities are specified)
	if policy.RequiredCapability != "" && len(allowedCapabilities) > 0 {
		if !hasCapability(allowedCapabilities, policy.RequiredCapability) {
			return EvaluationResult{
				Allowed:      false,
				RequiresHITL: false,
				Risk:         policy.Risk,
				Reason:       fmt.Sprintf("tool %q requires capability %q which is not granted in allowed scope", toolName, policy.RequiredCapability),
			}
		}
	}

	// Rule 3: High risk tools in interactive mode require Human-In-The-Loop clearance
	if policy.Risk == RiskHigh {
		return EvaluationResult{
			Allowed:      true,
			RequiresHITL: true,
			Risk:         RiskHigh,
			Reason:       fmt.Sprintf("tool %q is classified as HIGH risk and requires user approval", toolName),
		}
	}

	// Safe to execute immediately
	return EvaluationResult{
		Allowed:      true,
		RequiresHITL: false,
		Risk:         policy.Risk,
		Reason:       "action conforms to safety policies",
	}
}

func (g *Gatekeeper) registerDefaults() {
	// Low Risk (Read-only)
	lowRiskTools := []struct {
		name string
		cap  string
	}{
		{"fs_read", "fs_read"},
		{"fs_list", "fs_read"},
		{"fs_ripgrep", "fs_read"},
		{"git_status", "git"},
		{"git_diff", "git"},
		{"net_search", "network"},
		{"net_fetch", "network"},
		{"gmail_list", "email"},
		{"gmail_read", "email"},
		{"calendar_list", "calendar"},
		{"classroom_list_courses", "classroom"},
		{"classroom_list_posts", "classroom"},
		{"classroom_list_assignments", "classroom"},
		{"classroom_get_assignment", "classroom"},
		{"classroom_list_announcements", "classroom"},
		{"memory_search", "memory"},
		{"memory_read", "memory"},
		{"consult_memory", "memory"},
		{"curiosity_scan_system", "curiosity"},
		{"curiosity_scan_directories", "curiosity"},
		{"curiosity_scan_apps", "curiosity"},
		{"curiosity_scan_bindings", "curiosity"},
		{"curiosity_save_audit", "memory"},
		{"curiosity_profile_gap_check", "memory"},
		{"curiosity_get_questions", "curiosity"},
		{"curiosity_ask_question", "curiosity"},
		{"curiosity_remember_fact", "memory"},
		{"config_list_agents", "config"},
		{"config_list_models", "config"},
		{"config_list_tools", "config"},
		{"config_get_system", "config"},
		{"config_list_personas", "config"},
		{"config_get_speech", "config"},
		{"audio_speak", "system:hardware"},
		{"github_auth_status", "github:read"},
		{"github_get_profile", "github:read"},
		{"github_list_repos", "github:read"},
		{"github_get_recent_activity", "github:read"},
		{"github_list_commits", "github:read"},
		{"github_list_branches", "github:read"},
		{"github_get_file_content", "github:read"},
		{"github_search_code", "github:read"},
		{"sys_notify", "notify"},
		{"sys_alarm_ring", "notify"},
		{"schedule_list", "scheduler"},
		{"schedule_history", "scheduler"},
		{"schedule_presets", "scheduler"},
		{"schedule_snooze", "scheduler"},
		{"schedule_dismiss", "scheduler"},
	}
	for _, t := range lowRiskTools {
		g.RegisterPolicy(ToolPolicy{
			ToolName:            t.name,
			Risk:                RiskLow,
			RequiresInteractive: false,
			RequiredCapability:  t.cap,
		})
	}

	// Medium Risk (Non-destructive modifications)
	mediumRiskTools := []struct {
		name string
		cap  string
	}{
		{"fs_write", "fs_write"},
		{"gmail_send_draft", "email"},
		{"memory_store_fact", "memory"},
		{"memory_update_profile", "memory"},
		{"memory_update_account", "memory"},
		{"memory_add", "memory"},
		{"memory_create", "memory"},
		{"memory_remove", "memory"},
		{"config_set_agent_status", "config"},
		{"config_set_agent_model", "config"},
		{"config_set_tool_status", "config"},
		{"config_set_system", "config"},
		{"config_set_persona", "config"},
		{"config_set_speech", "config"},
		{"schedule_create", "scheduler"},
		{"schedule_update", "scheduler"},
		{"schedule_delete", "scheduler"},
		{"schedule_trigger_now", "scheduler"},
	}
	for _, t := range mediumRiskTools {
		g.RegisterPolicy(ToolPolicy{
			ToolName:            t.name,
			Risk:                RiskMedium,
			RequiresInteractive: false,
			RequiredCapability:  t.cap,
		})
	}

	// Standard specialist worker agents
	workerAgents := []struct {
		name string
		cap  string
	}{
		{"system", "system"},
		{"browser", "browser"},
		{"research", "research"},
		{"productivity", "productivity"},
		{"memory", "memory"},
		{"curiosity", "curiosity"},
		{"config", "config"},
		{"manager", "manager"},
		{"summarizer", "summarizer"},
	}
	for _, w := range workerAgents {
		g.RegisterPolicy(ToolPolicy{
			ToolName:            w.name,
			Risk:                RiskLow,
			RequiresInteractive: false,
			RequiredCapability:  w.cap,
		})
	}

	// High Risk (Destructive actions & shell execution)
	highRiskTools := []struct {
		name string
		cap  string
	}{
		{"sys_exec", "system_exec"},
		{"sys_kill", "system_kill"},
		{"fs_delete", "fs_delete"},
		{"git_commit", "git"},
		{"git_push", "git"},
		{"memory_delete", "memory"},
	}
	for _, t := range highRiskTools {
		g.RegisterPolicy(ToolPolicy{
			ToolName:            t.name,
			Risk:                RiskHigh,
			RequiresInteractive: true,
			RequiredCapability:  t.cap,
		})
	}
}

func hasCapability(caps []string, required string) bool {
	for _, c := range caps {
		if c == "*" || strings.EqualFold(c, required) {
			return true
		}
	}
	return false
}
