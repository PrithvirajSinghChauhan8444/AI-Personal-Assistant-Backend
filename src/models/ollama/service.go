package ollama

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

const defaultHost = "http://localhost:11434"

// ModelInfo captures metadata about an available local Ollama model.
type ModelInfo struct {
	Name              string `json:"name"`
	DisplayName       string `json:"display_name"`
	Description       string `json:"description"`
	Size              int64  `json:"size"`
	ParameterSize     string `json:"parameter_size"`
	QuantizationLevel string `json:"quantization_level"`
	Family            string `json:"family"`
}

// ModelService provides access to discover and inspect local Ollama models.
type ModelService struct {
	host         string
	httpClient   *http.Client
	cachedModels []ModelInfo
	lastFetched  time.Time
	cacheTTL     time.Duration
	mu           sync.RWMutex
}

// NewModelService creates an initialized ModelService discovering OLLAMA_HOST if omitted.
func NewModelService(host string) *ModelService {
	if strings.TrimSpace(host) == "" {
		host = resolveHost()
	}
	return &ModelService{
		host:       strings.TrimRight(strings.TrimSpace(host), "/"),
		httpClient: &http.Client{Timeout: 5 * time.Second},
		cacheTTL:   5 * time.Minute,
	}
}

// resolveHost searches environment variables and .env files for OLLAMA_HOST.
func resolveHost() string {
	if host := strings.TrimSpace(os.Getenv("OLLAMA_HOST")); host != "" {
		return host
	}

	candidates := []string{
		"config/.env",
		".env",
		"../config/.env",
		"../.env",
		"../../config/.env",
		"../../.env",
		"../../../config/.env",
		"../../../.env",
	}

	for _, envPath := range candidates {
		if f, err := os.Open(envPath); err == nil {
			scanner := bufio.NewScanner(f)
			for scanner.Scan() {
				line := strings.TrimSpace(scanner.Text())
				if strings.HasPrefix(line, "#") || !strings.Contains(line, "=") {
					continue
				}
				parts := strings.SplitN(line, "=", 2)
				k := strings.TrimSpace(parts[0])
				v := strings.Trim(strings.TrimSpace(parts[1]), "\"'")
				if k == "OLLAMA_HOST" && v != "" {
					_ = f.Close()
					return v
				}
			}
			_ = f.Close()
		}
	}
	return defaultHost
}

// SetHost updates the Ollama endpoint and clears any cached models.
func (s *ModelService) SetHost(host string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.TrimSpace(host) == "" {
		host = defaultHost
	}
	s.host = strings.TrimRight(strings.TrimSpace(host), "/")
	s.cachedModels = nil
}

type tagsResponse struct {
	Models []tagModel `json:"models"`
}

type tagModel struct {
	Name    string `json:"name"`
	Model   string `json:"model"`
	Size    int64  `json:"size"`
	Details struct {
		Family            string `json:"family"`
		ParameterSize     string `json:"parameter_size"`
		QuantizationLevel string `json:"quantization_level"`
	} `json:"details"`
}

// ListModels queries the local Ollama /api/tags endpoint and returns available models.
func (s *ModelService) ListModels(ctx context.Context, forceRefresh bool) ([]ModelInfo, error) {
	s.mu.RLock()
	if !forceRefresh && len(s.cachedModels) > 0 && time.Since(s.lastFetched) < s.cacheTTL {
		cached := make([]ModelInfo, len(s.cachedModels))
		copy(cached, s.cachedModels)
		s.mu.RUnlock()
		return cached, nil
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()

	if !forceRefresh && len(s.cachedModels) > 0 && time.Since(s.lastFetched) < s.cacheTTL {
		cached := make([]ModelInfo, len(s.cachedModels))
		copy(cached, s.cachedModels)
		return cached, nil
	}

	url := s.host + "/api/tags"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create ollama tags request: %w", err)
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to query ollama at %s: %w", s.host, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("ollama returned status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed tagsResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("failed to decode ollama tags response: %w", err)
	}

	models := make([]ModelInfo, 0, len(parsed.Models))
	for _, m := range parsed.Models {
		name := m.Name
		if name == "" {
			name = m.Model
		}
		if name == "" {
			continue
		}
		models = append(models, ModelInfo{
			Name:              name,
			DisplayName:       formatDisplayName(name, m.Details.ParameterSize, m.Details.QuantizationLevel),
			Description:       formatDescription(m.Details.Family, m.Details.ParameterSize, m.Details.QuantizationLevel, m.Size),
			Size:              m.Size,
			ParameterSize:     m.Details.ParameterSize,
			QuantizationLevel: m.Details.QuantizationLevel,
			Family:            m.Details.Family,
		})
	}

	sort.Slice(models, func(i, j int) bool {
		return models[i].Name < models[j].Name
	})

	s.cachedModels = models
	s.lastFetched = time.Now()

	result := make([]ModelInfo, len(models))
	copy(result, models)
	return result, nil
}

// GetModel retrieves metadata for a specific Ollama model name.
func (s *ModelService) GetModel(ctx context.Context, modelName string) (*ModelInfo, error) {
	clean := strings.TrimPrefix(strings.TrimSpace(modelName), "ollama:")
	models, err := s.ListModels(ctx, false)
	if err != nil {
		return nil, err
	}
	for _, m := range models {
		if strings.EqualFold(m.Name, clean) {
			return &m, nil
		}
	}
	return nil, fmt.Errorf("ollama model %q not found in available models", modelName)
}

func formatDisplayName(name, paramSize, quant string) string {
	var meta []string
	if paramSize != "" {
		meta = append(meta, paramSize)
	}
	if quant != "" {
		meta = append(meta, quant)
	}
	if len(meta) == 0 {
		return fmt.Sprintf("Ollama %s", name)
	}
	return fmt.Sprintf("Ollama %s (%s)", name, strings.Join(meta, ", "))
}

func formatDescription(family, paramSize, quant string, sizeBytes int64) string {
	var parts []string
	if family != "" {
		parts = append(parts, "family: "+family)
	}
	if paramSize != "" {
		parts = append(parts, "params: "+paramSize)
	}
	if quant != "" {
		parts = append(parts, "quant: "+quant)
	}
	if sizeBytes > 0 {
		gb := float64(sizeBytes) / (1024 * 1024 * 1024)
		parts = append(parts, fmt.Sprintf("size: %.1fGB", gb))
	}
	if len(parts) == 0 {
		return "Local Ollama model"
	}
	return "Local Ollama model (" + strings.Join(parts, ", ") + ")"
}
