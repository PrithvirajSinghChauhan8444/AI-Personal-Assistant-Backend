package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"assistant/src/orchestrator/manifest"
)

// ErrPersonaNotFound is returned when the requested persona file does not exist in config/personas/.
var ErrPersonaNotFound = errors.New("persona not found")

// PersonaInfo describes an available assistant persona markdown definition.
type PersonaInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Active      bool   `json:"active"`
}

// ListPersonas reads all markdown personas from config/personas/ and marks the active one from config/system.json.
func (g *Gateway) ListPersonas() ([]PersonaInfo, string, error) {
	catalogMu.Lock()
	defer catalogMu.Unlock()

	return listPersonasUnlocked(manifest.ResolvePath("config/personas"), manifest.ResolvePath("config/system.json"))
}

// GetActivePersona returns the currently configured persona ID from config/system.json.
func (g *Gateway) GetActivePersona() (string, error) {
	catalogMu.Lock()
	defer catalogMu.Unlock()

	return readActivePersonaID(manifest.ResolvePath("config/system.json")), nil
}

// SetActivePersona switches the active persona mid-chat by persisting it to config/system.json.
func (g *Gateway) SetActivePersona(personaID string) (PersonaInfo, error) {
	cleanID := strings.ToLower(strings.TrimSpace(personaID))
	if cleanID == "" {
		return PersonaInfo{}, errors.New("persona name cannot be empty")
	}

	catalogMu.Lock()
	personasDir := manifest.ResolvePath("config/personas")
	sysPath := manifest.ResolvePath("config/system.json")

	items, _, err := listPersonasUnlocked(personasDir, sysPath)
	if err != nil {
		catalogMu.Unlock()
		return PersonaInfo{}, err
	}

	var matched *PersonaInfo
	var names []string
	for i := range items {
		names = append(names, items[i].ID)
		if items[i].ID == cleanID {
			items[i].Active = true
			matched = &items[i]
		}
	}
	if matched == nil {
		catalogMu.Unlock()
		return PersonaInfo{}, fmt.Errorf("%w: %q (available: %s)", ErrPersonaNotFound, cleanID, strings.Join(names, ", "))
	}

	cfg := make(map[string]interface{})
	if raw, readErr := os.ReadFile(sysPath); readErr == nil && len(raw) > 0 {
		if parseErr := json.Unmarshal(raw, &cfg); parseErr != nil {
			catalogMu.Unlock()
			return PersonaInfo{}, fmt.Errorf("failed to parse %q: %w", sysPath, parseErr)
		}
	}
	cfg["persona"] = cleanID

	if err := writeAtomicJSON(sysPath, cfg); err != nil {
		catalogMu.Unlock()
		return PersonaInfo{}, err
	}
	catalogMu.Unlock()

	if g != nil && g.hub != nil {
		g.hub.ProcessEvent(context.Background(), OutboundEvent{
			Type:      EventStatusUpdate,
			AgentName: "config",
			Timestamp: time.Now().UTC(),
			StatusMsg: fmt.Sprintf("Active persona switched to %q (live for next turn)", cleanID),
		})
	}

	return *matched, nil
}

func readActivePersonaID(sysPath string) string {
	data, err := os.ReadFile(sysPath)
	if err != nil {
		return "buddy"
	}
	var cfg map[string]interface{}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return "buddy"
	}
	if val, ok := cfg["persona"].(string); ok {
		clean := strings.ToLower(strings.TrimSpace(val))
		if clean != "" {
			return clean
		}
	}
	return "buddy"
}

func listPersonasUnlocked(personasDir, sysPath string) ([]PersonaInfo, string, error) {
	entries, err := os.ReadDir(personasDir)
	if err != nil {
		return nil, "", fmt.Errorf("failed to read personas directory %q: %w", personasDir, err)
	}

	activeID := readActivePersonaID(sysPath)
	var personas []PersonaInfo

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".md") {
			continue
		}
		id := strings.ToLower(strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name())))
		if id == "" {
			continue
		}
		raw, readErr := os.ReadFile(filepath.Join(personasDir, entry.Name()))
		if readErr != nil {
			continue
		}
		name, desc := parsePersonaMetadata(string(raw), id)
		personas = append(personas, PersonaInfo{
			ID:          id,
			Name:        name,
			Description: desc,
			Active:      id == activeID,
		})
	}

	sort.Slice(personas, func(i, j int) bool {
		return personas[i].ID < personas[j].ID
	})

	return personas, activeID, nil
}

func parsePersonaMetadata(raw, id string) (name, description string) {
	name = strings.ToUpper(id[:1]) + id[1:]
	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "# ") && name == strings.ToUpper(id[:1])+id[1:] {
			candidate := strings.TrimSpace(strings.TrimPrefix(trimmed, "# "))
			if candidate != "" {
				name = candidate
			}
			continue
		}
		if strings.HasPrefix(strings.ToLower(trimmed), "description:") {
			description = strings.TrimSpace(trimmed[len("description:"):])
			break
		}
		break
	}
	return name, description
}
