package fs

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"assistant/src/tools"
)

// AudioSpeakArgs defines input arguments for the audio_speak tool.
type AudioSpeakArgs struct {
	Text       string   `json:"text"`
	Engine     string   `json:"engine,omitempty"`
	Voice      string   `json:"voice,omitempty"`
	Speed      *float64 `json:"speed,omitempty"`
	OutputPath string   `json:"output_path,omitempty"`
	Play       *bool    `json:"play,omitempty"`
	Summarize  bool     `json:"summarize,omitempty"`
	UserPrompt string   `json:"user_prompt,omitempty"`
	Channel    string   `json:"channel,omitempty"`
}

// AudioSpeakTool synthesizes speech locally using Kokoro ONNX or Piper TTS.
type AudioSpeakTool struct {
	pythonBin  string
	repoRoot   string
	configPath string
}

// NewAudioSpeakTool constructs an AudioSpeakTool using the default config/speech.json.
func NewAudioSpeakTool() *AudioSpeakTool {
	return NewAudioSpeakToolWithConfig("")
}

// NewAudioSpeakToolWithConfig constructs an AudioSpeakTool bound to a specific config directory.
func NewAudioSpeakToolWithConfig(configDir string) *AudioSpeakTool {
	bin, root := resolvePythonBinary()
	cfgPath := ""
	if cleanDir := strings.TrimSpace(configDir); cleanDir != "" {
		cfgPath = filepath.Join(cleanDir, "speech.json")
	}
	return &AudioSpeakTool{
		pythonBin:  bin,
		repoRoot:   root,
		configPath: cfgPath,
	}
}

func (t *AudioSpeakTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:               "audio_speak",
		Category:           "system",
		Description:        "Synthesizes text to speech locally using Kokoro ONNX or Piper TTS according to config/speech.json, optionally playing aloud or saving a WAV file.",
		ParameterSchema:    `{"type":"object","properties":{"text":{"type":"string","description":"Text content to synthesize into speech"},"engine":{"type":"string","enum":["kokoro","piper"],"description":"Optional TTS engine override (defaults to config/speech.json)"},"voice":{"type":"string","description":"Optional voice ID (e.g. am_michael) or Piper .onnx filename"},"speed":{"type":"number","description":"Optional speech speed multiplier (e.g. 1.0, between 0.5 and 2.0)"},"output_path":{"type":"string","description":"Optional destination WAV file path"},"play":{"type":"boolean","description":"Whether to play audio aloud on speakers (default: true when output_path is omitted, false when output_path is set)"}},"required":["text"]}`,
		PromptUsageTip:     "Use audio_speak to read summaries, reminders, or text aloud locally, or to render speech to a WAV file via output_path.",
		Risk:               tools.RiskLow,
		RequiredCapability: "system:hardware",
	}
}

func (t *AudioSpeakTool) Execute(ctx context.Context, argsJSON string) (*tools.ToolResult, error) {
	var args AudioSpeakArgs
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return &tools.ToolResult{
			IsError:  true,
			ExitCode: 1,
			Stderr:   fmt.Sprintf("invalid arguments for audio_speak: %v", err),
		}, nil
	}

	text := strings.TrimSpace(args.Text)
	if text == "" {
		return &tools.ToolResult{
			IsError:  true,
			ExitCode: 1,
			Stderr:   "text cannot be empty",
		}, nil
	}

	engine := strings.ToLower(strings.TrimSpace(args.Engine))
	if engine != "" && engine != "kokoro" && engine != "piper" {
		return &tools.ToolResult{
			IsError:  true,
			ExitCode: 1,
			Stderr:   fmt.Sprintf("unsupported engine %q: must be 'kokoro' or 'piper'", args.Engine),
		}, nil
	}

	if args.Speed != nil && (*args.Speed <= 0 || *args.Speed > 3.0) {
		return &tools.ToolResult{
			IsError:  true,
			ExitCode: 1,
			Stderr:   fmt.Sprintf("invalid speed %.2f: must be > 0 and <= 3.0", *args.Speed),
		}, nil
	}

	cleanOutput := strings.TrimSpace(args.OutputPath)
	if cleanOutput != "" {
		absOut, err := filepath.Abs(cleanOutput)
		if err != nil {
			return &tools.ToolResult{
				IsError:  true,
				ExitCode: 1,
				Stderr:   fmt.Sprintf("cannot resolve output_path: %v", err),
			}, nil
		}
		cleanOutput = absOut
	}

	playAudio := cleanOutput == ""
	if args.Play != nil {
		playAudio = *args.Play
	}

	cmdArgs := []string{"-m", "src.models.audio.synthesizer", "--stdin", "--json"}
	if engine != "" {
		cmdArgs = append(cmdArgs, "--engine", engine)
	}
	if voice := strings.TrimSpace(args.Voice); voice != "" {
		cmdArgs = append(cmdArgs, "--voice", voice)
	}
	if args.Speed != nil {
		cmdArgs = append(cmdArgs, "--speed", strconv.FormatFloat(*args.Speed, 'f', -1, 64))
	}
	if cleanOutput != "" {
		cmdArgs = append(cmdArgs, "--output", cleanOutput)
	}
	if playAudio {
		cmdArgs = append(cmdArgs, "--play")
	} else {
		cmdArgs = append(cmdArgs, "--no-play")
	}
	if args.Summarize {
		cmdArgs = append(cmdArgs, "--summarize")
		if up := strings.TrimSpace(args.UserPrompt); up != "" {
			cmdArgs = append(cmdArgs, "--user-prompt", up)
		}
		if ch := strings.TrimSpace(args.Channel); ch != "" {
			cmdArgs = append(cmdArgs, "--channel", ch)
		}
	}
	if t.configPath != "" {
		cmdArgs = append(cmdArgs, "--config", t.configPath)
	}

	cmdCtx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()

	cmd := exec.CommandContext(cmdCtx, t.pythonBin, cmdArgs...)
	cmd.Dir = t.repoRoot
	cmd.Env = append(os.Environ(), fmt.Sprintf("PYTHONPATH=%s", t.repoRoot))
	cmd.Stdin = strings.NewReader(text)

	var stdoutBuf, stderrBuf bytes.Buffer
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &stderrBuf

	if err := cmd.Run(); err != nil {
		return &tools.ToolResult{
			IsError:  true,
			ExitCode: 1,
			Stdout:   stdoutBuf.String(),
			Stderr:   fmt.Sprintf("audio_speak failed: %v: %s", err, strings.TrimSpace(stderrBuf.String())),
		}, nil
	}

	outStr := strings.TrimSpace(stdoutBuf.String())
	var parsed struct {
		AudioPath string `json:"audio_path"`
	}
	_ = json.Unmarshal([]byte(outStr), &parsed)

	return &tools.ToolResult{
		Stdout:       outStr,
		Stderr:       stderrBuf.String(),
		ArtifactPath: parsed.AudioPath,
		ExitCode:     0,
	}, nil
}
