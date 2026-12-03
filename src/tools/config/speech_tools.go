package config

import (
	"context"
	"fmt"
	"os"
	"strings"

	"assistant/src/tools"
)

var validSpeechEngines = map[string]bool{
	"kokoro": true,
	"piper":  true,
}

// ConfigGetSpeechTool reads current neural TTS settings from config/speech.json.
type ConfigGetSpeechTool struct {
	deps Dependencies
}

func NewConfigGetSpeechTool(deps Dependencies) *ConfigGetSpeechTool {
	return &ConfigGetSpeechTool{deps: deps}
}

func (t *ConfigGetSpeechTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:               "config_get_speech",
		Category:           "config",
		Description:        "Reads the assistant's neural TTS configuration from config/speech.json (engine, speed, voices, sample_rate_hz, speaker_id).",
		ParameterSchema:    `{"type":"object","properties":{}}`,
		PromptUsageTip:     "Use before modifying speech settings so you can verify active engine and voices.",
		Risk:               tools.RiskLow,
		RequiredCapability: "config",
	}
}

func (t *ConfigGetSpeechTool) Execute(_ context.Context, _ string) (*tools.ToolResult, error) {
	speechPath := resolveConfigPath(t.deps.ConfigDir, "speech.json")
	cfg, err := readJSONMap(speechPath)
	if err != nil {
		if !os.IsNotExist(err) {
			return toolError(fmt.Sprintf("failed to read %s: %v", speechPath, err)), nil
		}
		cfg = defaultSpeechConfigMap()
	}
	return toolJSON(map[string]interface{}{
		"path":   speechPath,
		"config": cfg,
	})
}

// ConfigSetSpeechTool validates and updates allowlisted fields in config/speech.json.
type ConfigSetSpeechTool struct {
	deps Dependencies
}

func NewConfigSetSpeechTool(deps Dependencies) *ConfigSetSpeechTool {
	return &ConfigSetSpeechTool{deps: deps}
}

func (t *ConfigSetSpeechTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:               "config_set_speech",
		Category:           "config",
		Description:        "Safely updates neural TTS settings in config/speech.json (engine, speed, voice_kokoro, voice_piper, voice_piper_hi, voice_piper_en, sample_rate_hz, speaker_id). Takes effect immediately.",
		ParameterSchema:    `{"type":"object","properties":{"engine":{"type":"string","enum":["kokoro","piper"],"description":"Primary local TTS engine"},"speed":{"type":"number","description":"Playback speed multiplier between 0.5 and 2.0"},"voice_kokoro":{"type":"string","description":"Kokoro voice preset (e.g. am_michael, af_bella)"},"voice_piper":{"type":"string","description":"Default Piper ONNX voice filename"},"voice_piper_hi":{"type":"string","description":"Piper ONNX voice filename for Hindi text"},"voice_piper_en":{"type":"string","description":"Piper ONNX voice filename for English text"},"sample_rate_hz":{"type":"integer","description":"Sample rate in Hz (e.g. 24000 for Kokoro, 22050 for Piper)"},"speaker_id":{"type":"integer","description":"Optional multi-speaker Piper ID (>= 0)"},"clear_speaker_id":{"type":"boolean","description":"Set true to reset speaker_id to null"}}}`,
		PromptUsageTip:     "Use config_get_speech first to inspect current values. Changes apply immediately on the next TTS synthesis without restart.",
		Risk:               tools.RiskMedium,
		RequiredCapability: "config",
	}
}

func (t *ConfigSetSpeechTool) Execute(_ context.Context, argsJSON string) (*tools.ToolResult, error) {
	var args struct {
		Engine         *string  `json:"engine"`
		Speed          *float64 `json:"speed"`
		VoiceKokoro    *string  `json:"voice_kokoro"`
		VoicePiper     *string  `json:"voice_piper"`
		VoicePiperHi   *string  `json:"voice_piper_hi"`
		VoicePiperEn   *string  `json:"voice_piper_en"`
		SampleRateHz   *int     `json:"sample_rate_hz"`
		SpeakerID      *int     `json:"speaker_id"`
		ClearSpeakerID bool     `json:"clear_speaker_id"`
	}
	if errRes := decodeArgs(argsJSON, &args); errRes != nil {
		return errRes, nil
	}

	speechPath := resolveConfigPath(t.deps.ConfigDir, "speech.json")
	cfg, err := readJSONMap(speechPath)
	if err != nil {
		if !os.IsNotExist(err) {
			return toolError(fmt.Sprintf("failed to read %s: %v", speechPath, err)), nil
		}
		cfg = defaultSpeechConfigMap()
	}

	var updated []string
	if args.Engine != nil {
		eng := strings.ToLower(strings.TrimSpace(*args.Engine))
		if !validSpeechEngines[eng] {
			return toolError("engine must be one of: kokoro, piper"), nil
		}
		cfg["engine"] = eng
		updated = append(updated, "engine")
	}

	if args.Speed != nil {
		if *args.Speed < 0.5 || *args.Speed > 2.0 {
			return toolError("speed must be between 0.5 and 2.0"), nil
		}
		cfg["speed"] = *args.Speed
		updated = append(updated, "speed")
	}

	stringFields := []struct {
		key string
		val *string
	}{
		{"voice_kokoro", args.VoiceKokoro},
		{"voice_piper", args.VoicePiper},
		{"voice_piper_hi", args.VoicePiperHi},
		{"voice_piper_en", args.VoicePiperEn},
	}
	for _, field := range stringFields {
		if field.val == nil {
			continue
		}
		clean := strings.TrimSpace(*field.val)
		if clean == "" {
			return toolError(fmt.Sprintf("%s cannot be empty", field.key)), nil
		}
		cfg[field.key] = clean
		updated = append(updated, field.key)
	}

	if args.SampleRateHz != nil {
		if *args.SampleRateHz < 8000 || *args.SampleRateHz > 96000 {
			return toolError("sample_rate_hz must be between 8000 and 96000"), nil
		}
		cfg["sample_rate_hz"] = *args.SampleRateHz
		updated = append(updated, "sample_rate_hz")
	}

	if args.ClearSpeakerID {
		cfg["speaker_id"] = nil
		updated = append(updated, "speaker_id")
	} else if args.SpeakerID != nil {
		if *args.SpeakerID < 0 {
			return toolError("speaker_id must be >= 0"), nil
		}
		cfg["speaker_id"] = *args.SpeakerID
		updated = append(updated, "speaker_id")
	}

	if len(updated) == 0 {
		return toolError("no supported speech settings fields provided to update"), nil
	}

	if err := writeJSONAtomic(speechPath, cfg); err != nil {
		return toolError(fmt.Sprintf("failed to write %s: %v", speechPath, err)), nil
	}

	return toolJSON(map[string]interface{}{
		"path":             speechPath,
		"updated_keys":     updated,
		"config":           cfg,
		"restart_required": false,
		"message":          "Saved to speech.json. Applies immediately on the next speech synthesis.",
	})
}

func defaultSpeechConfigMap() map[string]interface{} {
	return map[string]interface{}{
		"engine":         "kokoro",
		"speed":          1.0,
		"voice_kokoro":   "am_michael",
		"voice_piper":    "en_US-lessac-medium.onnx",
		"voice_piper_hi": "hi_IN-pratham-medium.onnx",
		"voice_piper_en": "en_US-lessac-medium.onnx",
		"sample_rate_hz": 24000,
		"speaker_id":     nil,
	}
}
