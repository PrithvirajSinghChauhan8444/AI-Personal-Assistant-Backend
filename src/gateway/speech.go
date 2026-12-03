package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"assistant/src/orchestrator/manifest"
	"assistant/src/tools"
	"assistant/src/tools/fs"
)

// SpeechConfig mirrors config/speech.json for local neural TTS (Kokoro ONNX / Piper).
type SpeechConfig struct {
	Engine       string  `json:"engine"`
	Speed        float64 `json:"speed"`
	VoiceKokoro  string  `json:"voice_kokoro"`
	VoicePiper   string  `json:"voice_piper"`
	VoicePiperHi string  `json:"voice_piper_hi"`
	VoicePiperEn string  `json:"voice_piper_en"`
	SampleRateHz int     `json:"sample_rate_hz"`
	SpeakerID    *int    `json:"speaker_id"`
}

// SpeechConfigUpdate defines partial updates allowed on config/speech.json.
type SpeechConfigUpdate struct {
	Engine         *string  `json:"engine,omitempty"`
	Speed          *float64 `json:"speed,omitempty"`
	VoiceKokoro    *string  `json:"voice_kokoro,omitempty"`
	VoicePiper     *string  `json:"voice_piper,omitempty"`
	VoicePiperHi   *string  `json:"voice_piper_hi,omitempty"`
	VoicePiperEn   *string  `json:"voice_piper_en,omitempty"`
	SampleRateHz   *int     `json:"sample_rate_hz,omitempty"`
	SpeakerID      *int     `json:"speaker_id,omitempty"`
	ClearSpeakerID bool     `json:"clear_speaker_id,omitempty"`
}

func defaultSpeechConfig() SpeechConfig {
	return SpeechConfig{
		Engine:       "kokoro",
		Speed:        1.0,
		VoiceKokoro:  "am_michael",
		VoicePiper:   "en_US-lessac-medium.onnx",
		VoicePiperHi: "hi_IN-pratham-medium.onnx",
		VoicePiperEn: "en_US-lessac-medium.onnx",
		SampleRateHz: 24000,
		SpeakerID:    nil,
	}
}

// GetSpeechConfig reads the active neural TTS configuration from config/speech.json.
func (g *Gateway) GetSpeechConfig() (SpeechConfig, error) {
	catalogMu.Lock()
	defer catalogMu.Unlock()

	return readSpeechConfigFile(manifest.ResolvePath("config/speech.json"))
}

// UpdateSpeechConfig validates and persists partial updates to config/speech.json.
func (g *Gateway) UpdateSpeechConfig(patch SpeechConfigUpdate) (SpeechConfig, error) {
	catalogMu.Lock()
	speechPath := manifest.ResolvePath("config/speech.json")
	cfg, err := readSpeechConfigFile(speechPath)
	if err != nil {
		catalogMu.Unlock()
		return SpeechConfig{}, err
	}

	changed := false
	if patch.Engine != nil {
		eng := strings.ToLower(strings.TrimSpace(*patch.Engine))
		if eng != "kokoro" && eng != "piper" {
			catalogMu.Unlock()
			return SpeechConfig{}, fmt.Errorf("invalid speech engine %q: must be 'kokoro' or 'piper'", *patch.Engine)
		}
		cfg.Engine = eng
		changed = true
	}

	if patch.Speed != nil {
		if *patch.Speed < 0.5 || *patch.Speed > 2.0 {
			catalogMu.Unlock()
			return SpeechConfig{}, fmt.Errorf("invalid speech speed %.2f: must be between 0.5 and 2.0", *patch.Speed)
		}
		cfg.Speed = *patch.Speed
		changed = true
	}

	if patch.VoiceKokoro != nil {
		v := strings.TrimSpace(*patch.VoiceKokoro)
		if v == "" {
			catalogMu.Unlock()
			return SpeechConfig{}, errors.New("voice_kokoro cannot be empty")
		}
		cfg.VoiceKokoro = v
		changed = true
	}

	if patch.VoicePiper != nil {
		v := strings.TrimSpace(*patch.VoicePiper)
		if v == "" {
			catalogMu.Unlock()
			return SpeechConfig{}, errors.New("voice_piper cannot be empty")
		}
		cfg.VoicePiper = v
		changed = true
	}

	if patch.VoicePiperHi != nil {
		v := strings.TrimSpace(*patch.VoicePiperHi)
		if v == "" {
			catalogMu.Unlock()
			return SpeechConfig{}, errors.New("voice_piper_hi cannot be empty")
		}
		cfg.VoicePiperHi = v
		changed = true
	}

	if patch.VoicePiperEn != nil {
		v := strings.TrimSpace(*patch.VoicePiperEn)
		if v == "" {
			catalogMu.Unlock()
			return SpeechConfig{}, errors.New("voice_piper_en cannot be empty")
		}
		cfg.VoicePiperEn = v
		changed = true
	}

	if patch.SampleRateHz != nil {
		if *patch.SampleRateHz < 8000 || *patch.SampleRateHz > 96000 {
			catalogMu.Unlock()
			return SpeechConfig{}, fmt.Errorf("invalid sample_rate_hz %d: must be between 8000 and 96000", *patch.SampleRateHz)
		}
		cfg.SampleRateHz = *patch.SampleRateHz
		changed = true
	}

	if patch.ClearSpeakerID {
		cfg.SpeakerID = nil
		changed = true
	} else if patch.SpeakerID != nil {
		if *patch.SpeakerID < 0 {
			catalogMu.Unlock()
			return SpeechConfig{}, fmt.Errorf("invalid speaker_id %d: must be >= 0", *patch.SpeakerID)
		}
		id := *patch.SpeakerID
		cfg.SpeakerID = &id
		changed = true
	}

	if !changed {
		catalogMu.Unlock()
		return SpeechConfig{}, errors.New("no speech configuration fields provided")
	}

	if err := writeAtomicJSON(speechPath, cfg); err != nil {
		catalogMu.Unlock()
		return SpeechConfig{}, err
	}
	catalogMu.Unlock()

	if g != nil && g.hub != nil {
		g.hub.ProcessEvent(context.Background(), OutboundEvent{
			Type:      EventStatusUpdate,
			AgentName: "config",
			Timestamp: time.Now().UTC(),
			StatusMsg: fmt.Sprintf("Speech config updated (engine=%s, speed=%.1fx)", cfg.Engine, cfg.Speed),
		})
	}

	return cfg, nil
}

func readSpeechConfigFile(speechPath string) (SpeechConfig, error) {
	cfg := defaultSpeechConfig()
	raw, err := os.ReadFile(speechPath)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return SpeechConfig{}, fmt.Errorf("failed to read %q: %w", speechPath, err)
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return cfg, nil
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return SpeechConfig{}, fmt.Errorf("failed to parse %q: %w", speechPath, err)
	}
	if cfg.Engine == "" {
		cfg.Engine = "kokoro"
	}
	if cfg.Speed <= 0 {
		cfg.Speed = 1.0
	}
	if cfg.SampleRateHz <= 0 {
		cfg.SampleRateHz = 24000
	}
	return cfg, nil
}

// SpeechPlayOptions configures local or file-backed speech synthesis via Gateway.SpeakText.
type SpeechPlayOptions struct {
	Engine     string
	Voice      string
	Speed      *float64
	OutputPath string
	Play       *bool
	MaxChars   int
	Summarize  bool
	UserPrompt string
	Channel    string
}

// SpeechSynthesisMeta mirrors the JSON telemetry emitted by audio_speak.
type SpeechSynthesisMeta struct {
	AudioPath       string  `json:"audio_path"`
	Engine          string  `json:"engine"`
	Voice           string  `json:"voice"`
	SampleRateHz    int     `json:"sample_rate_hz"`
	DurationSeconds float64 `json:"duration_seconds"`
	Language        string  `json:"language"`
	Played          bool    `json:"played"`
	FallbackUsed    bool    `json:"fallback_used"`
	SpokenText      string  `json:"spoken_text"`
}

var (
	reFencedCodeBlock = regexp.MustCompile("(?s)```.*?```")
	reMarkdownTable   = regexp.MustCompile(`(?m)(?:^\s*\|.+\|\s*(?:\r?\n|$))+`)
	reMarkdownLink    = regexp.MustCompile(`\[([^\]]+)\]\([^)]+\)`)
	reHeadingPrefix   = regexp.MustCompile(`(?m)^\s{0,3}#{1,6}\s+`)
	reQuotePrefix     = regexp.MustCompile(`(?m)^\s{0,3}>\s?`)
	reBulletPrefix    = regexp.MustCompile(`(?m)^\s{0,3}[-*+]\s+`)
	reWhitespaceRun   = regexp.MustCompile(`\s+`)
)

// SetSpeechTool overrides the underlying audio_speak tool implementation (intended for tests).
func (g *Gateway) SetSpeechTool(tool tools.Tool) {
	if g == nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.speechTool = tool
}

// PrepareSpeakableText strips Markdown formatting, tables, and code blocks so neural TTS reads naturally.
func PrepareSpeakableText(raw string, maxChars int) string {
	clean := strings.TrimSpace(raw)
	if clean == "" {
		return ""
	}
	clean = reFencedCodeBlock.ReplaceAllString(clean, " Code block omitted. ")
	clean = reMarkdownTable.ReplaceAllString(clean, " Table details are shown on your screen. ")
	clean = reMarkdownLink.ReplaceAllString(clean, "$1")
	clean = reHeadingPrefix.ReplaceAllString(clean, "")
	clean = reQuotePrefix.ReplaceAllString(clean, "")
	clean = reBulletPrefix.ReplaceAllString(clean, "")
	clean = strings.NewReplacer("`", "", "**", "", "__", "", "~~", "", "*", "").Replace(clean)
	clean = strings.TrimSpace(reWhitespaceRun.ReplaceAllString(clean, " "))

	if maxChars > 0 {
		runes := []rune(clean)
		if len(runes) > maxChars {
			cut := maxChars
			for cut > maxChars/2 && runes[cut-1] != ' ' && runes[cut-1] != '.' {
				cut--
			}
			clean = strings.TrimSpace(string(runes[:cut]))
		}
	}
	return clean
}

// SpeakText converts markdown/raw assistant output to clean speech and plays or writes it via audio_speak.
func (g *Gateway) SpeakText(ctx context.Context, rawText string, opts SpeechPlayOptions) (SpeechSynthesisMeta, error) {
	speakable := strings.TrimSpace(rawText)
	if !opts.Summarize {
		speakable = PrepareSpeakableText(rawText, opts.MaxChars)
	}
	if speakable == "" {
		return SpeechSynthesisMeta{}, errors.New("no speakable text")
	}

	var tool tools.Tool
	if g != nil {
		g.mu.RLock()
		tool = g.speechTool
		g.mu.RUnlock()
	}
	if tool == nil {
		tool = fs.NewAudioSpeakTool()
	}

	payload := map[string]interface{}{
		"text": speakable,
	}
	if opts.Summarize {
		payload["summarize"] = true
		if strings.TrimSpace(opts.UserPrompt) != "" {
			payload["user_prompt"] = strings.TrimSpace(opts.UserPrompt)
		}
		if strings.TrimSpace(opts.Channel) != "" {
			payload["channel"] = strings.TrimSpace(opts.Channel)
		}
	}
	if strings.TrimSpace(opts.Engine) != "" {
		payload["engine"] = strings.TrimSpace(opts.Engine)
	}
	if strings.TrimSpace(opts.Voice) != "" {
		payload["voice"] = strings.TrimSpace(opts.Voice)
	}
	if opts.Speed != nil {
		payload["speed"] = *opts.Speed
	}
	if strings.TrimSpace(opts.OutputPath) != "" {
		payload["output_path"] = strings.TrimSpace(opts.OutputPath)
	}
	if opts.Play != nil {
		payload["play"] = *opts.Play
	}

	argsBytes, err := json.Marshal(payload)
	if err != nil {
		return SpeechSynthesisMeta{}, fmt.Errorf("failed to marshal speech options: %w", err)
	}

	// Serialize playback calls so consecutive turns do not talk over each other.
	if g != nil && opts.OutputPath == "" {
		g.speechMu.Lock()
		defer g.speechMu.Unlock()
	}

	res, err := tool.Execute(ctx, string(argsBytes))
	if err != nil {
		return SpeechSynthesisMeta{}, err
	}
	if res == nil {
		return SpeechSynthesisMeta{}, errors.New("audio_speak returned nil result")
	}
	if res.IsError {
		return SpeechSynthesisMeta{}, errors.New(strings.TrimSpace(res.Stderr))
	}

	var meta SpeechSynthesisMeta
	if strings.TrimSpace(res.Stdout) != "" {
		_ = json.Unmarshal([]byte(res.Stdout), &meta)
	}
	return meta, nil
}

// ParseVoiceCommand parses arguments to `/voice` across CLI, TUI, and Telegram adapters.
// Returns action in {"status", "on", "off", "toggle", "engine"} and optional engine name.
func ParseVoiceCommand(arg string) (action string, engine string, err error) {
	clean := strings.ToLower(strings.TrimSpace(arg))
	switch clean {
	case "", "status":
		return "status", "", nil
	case "on", "enable", "true":
		return "on", "", nil
	case "off", "disable", "false":
		return "off", "", nil
	case "toggle":
		return "toggle", "", nil
	case "kokoro", "piper":
		return "engine", clean, nil
	default:
		return "", "", fmt.Errorf("unknown /voice argument %q (use: on, off, toggle, status, kokoro, piper)", arg)
	}
}

// ResponseTextCollector accumulates final assistant response tokens for a turn,
// preferring terminal summarizer output over intermediate worker chatter.
type ResponseTextCollector struct {
	buf         strings.Builder
	activeAgent string
}

// Process inspects a streaming OutboundEvent and updates the collected response text.
func (c *ResponseTextCollector) Process(ev OutboundEvent) {
	if ev.Type != EventTokenChunk || ev.TextDelta == "" {
		return
	}
	if strings.EqualFold(ev.AgentName, "summarizer") && c.activeAgent != "summarizer" {
		c.buf.Reset()
		c.activeAgent = "summarizer"
	}
	c.buf.WriteString(ev.TextDelta)
}

// Text returns the trimmed accumulated final response text.
func (c *ResponseTextCollector) Text() string {
	return strings.TrimSpace(c.buf.String())
}


