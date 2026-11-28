package bootstrap

import (
	"context"
	"sort"

	"assistant/src/gateway"
	configtools "assistant/src/tools/config"
)

type routerReloader interface {
	ReloadRouter() error
}

type configControlAdapter struct {
	gw     *gateway.Gateway
	router routerReloader
}

func newConfigControlAdapter(gw *gateway.Gateway, router routerReloader) *configControlAdapter {
	return &configControlAdapter{gw: gw, router: router}
}

func (a *configControlAdapter) ListAgents() ([]configtools.AgentInfo, error) {
	snap, err := a.gw.GetAgentCatalog()
	if err != nil {
		return nil, err
	}
	list := make([]configtools.AgentInfo, 0, len(snap.Agents))
	for _, ag := range snap.Agents {
		list = append(list, configtools.AgentInfo{
			Identifier:    ag.Identifier,
			DisplayName:   ag.DisplayName,
			Enabled:       ag.Enabled,
			IsCore:        ag.IsCore,
			AssignedModel: ag.AssignedModel,
			ModelOverride: ag.ModelOverride,
			Capabilities:  ag.Capabilities,
			DeclaredTools: ag.DeclaredTools,
			ConfigPath:    ag.ConfigPath,
		})
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].Identifier < list[j].Identifier
	})
	return list, nil
}

func (a *configControlAdapter) SetAgentStatus(agentID string, enabled bool) error {
	return a.gw.SetAgentStatus(agentID, enabled)
}

func (a *configControlAdapter) UpdateAgentModel(agentID string, modelName string) error {
	return a.gw.UpdateAgentModel(agentID, modelName)
}

func (a *configControlAdapter) UpdateAgentParams(agentID string, temperature *float64, maxIterations *int) error {
	return a.gw.UpdateAgentConfig(agentID, gateway.AgentConfigUpdate{
		Temperature:   temperature,
		MaxIterations: maxIterations,
	})
}

func (a *configControlAdapter) ListAvailableModels(ctx context.Context, forceRefresh bool) ([]configtools.ModelInfo, error) {
	models, err := a.gw.ListAvailableModels(ctx, forceRefresh)
	if err != nil {
		return nil, err
	}
	out := make([]configtools.ModelInfo, 0, len(models))
	for _, m := range models {
		out = append(out, configtools.ModelInfo{
			Name:        m.Name,
			DisplayName: m.DisplayName,
			Description: m.Description,
		})
	}
	return out, nil
}

func (a *configControlAdapter) ReloadRouter() error {
	if a.router == nil {
		return nil
	}
	return a.router.ReloadRouter()
}
