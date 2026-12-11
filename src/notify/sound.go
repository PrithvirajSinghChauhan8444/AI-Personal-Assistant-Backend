package notify

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"runtime"
	"time"
)

const (
	wavSampleRate    = 22050
	wavBitsPerSample = 16
	wavChannels      = 1
)

type toneSegment struct {
	freqHz     float64
	durationMs int
	amplitude  float64
}

// SynthesizeChimeWAV generates a self-contained PCM WAV chime in memory without external assets.
func SynthesizeChimeWAV(kind ChimeKind) ([]byte, error) {
	segments := chimeSegmentsForKind(kind)
	samples := renderToneSegments(segments)
	return encodePCM16WAV(samples, wavSampleRate)
}

func chimeSegmentsForKind(kind ChimeKind) []toneSegment {
	if kind == ChimeAlarm {
		return []toneSegment{
			{freqHz: 880, durationMs: 160, amplitude: 0.55},
			{freqHz: 0, durationMs: 60, amplitude: 0},
			{freqHz: 1174.66, durationMs: 160, amplitude: 0.55},
			{freqHz: 0, durationMs: 60, amplitude: 0},
			{freqHz: 1318.51, durationMs: 220, amplitude: 0.60},
		}
	}
	return []toneSegment{
		{freqHz: 659.25, durationMs: 110, amplitude: 0.40},
		{freqHz: 987.77, durationMs: 180, amplitude: 0.45},
	}
}

func renderToneSegments(segments []toneSegment) []int16 {
	totalSamples := 0
	for _, seg := range segments {
		totalSamples += (wavSampleRate * seg.durationMs) / 1000
	}

	samples := make([]int16, 0, totalSamples)
	for _, seg := range segments {
		count := (wavSampleRate * seg.durationMs) / 1000
		for i := 0; i < count; i++ {
			samples = append(samples, sampleAt(seg, i, count))
		}
	}
	return samples
}

func sampleAt(seg toneSegment, index, total int) int16 {
	if seg.freqHz <= 0 || seg.amplitude <= 0 || total == 0 {
		return 0
	}
	envelope := computeEnvelope(index, total)
	phase := 2.0 * math.Pi * seg.freqHz * float64(index) / float64(wavSampleRate)
	value := math.Sin(phase) * seg.amplitude * envelope
	return int16(value * math.MaxInt16)
}

func computeEnvelope(index, total int) float64 {
	fade := float64(wavSampleRate) * 0.015
	if fade < 1 {
		return 1.0
	}
	if float64(index) < fade {
		return float64(index) / fade
	}
	remaining := float64(total - 1 - index)
	if remaining < fade {
		return math.Max(0, remaining/fade)
	}
	return 1.0
}

func encodePCM16WAV(samples []int16, sampleRate int) ([]byte, error) {
	dataSize := uint32(len(samples) * 2)
	riffSize := uint32(36) + dataSize
	byteRate := uint32(sampleRate * wavChannels * wavBitsPerSample / 8)
	blockAlign := uint16(wavChannels * wavBitsPerSample / 8)

	buf := bytes.NewBuffer(make([]byte, 0, int(riffSize)+8))
	buf.WriteString("RIFF")
	_ = binary.Write(buf, binary.LittleEndian, riffSize)
	buf.WriteString("WAVEfmt ")
	_ = binary.Write(buf, binary.LittleEndian, uint32(16))
	_ = binary.Write(buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(buf, binary.LittleEndian, uint16(wavChannels))
	_ = binary.Write(buf, binary.LittleEndian, uint32(sampleRate))
	_ = binary.Write(buf, binary.LittleEndian, byteRate)
	_ = binary.Write(buf, binary.LittleEndian, blockAlign)
	_ = binary.Write(buf, binary.LittleEndian, uint16(wavBitsPerSample))
	buf.WriteString("data")
	_ = binary.Write(buf, binary.LittleEndian, dataSize)

	for _, s := range samples {
		_ = binary.Write(buf, binary.LittleEndian, s)
	}
	return buf.Bytes(), nil
}

// DefaultSoundPlayer plays system notification sounds with a synthesized WAV fallback.
type DefaultSoundPlayer struct {
	runner CommandRunner
	goos   string
}

// NewDefaultSoundPlayer creates a SoundPlayer using the host OS audio utilities.
func NewDefaultSoundPlayer(runner CommandRunner) *DefaultSoundPlayer {
	if runner == nil {
		runner = execCommandRunner{}
	}
	return &DefaultSoundPlayer{runner: runner, goos: runtime.GOOS}
}

// PlayChime plays a system sound if present or falls back to a synthesized WAV chime.
func (p *DefaultSoundPlayer) PlayChime(ctx context.Context, kind ChimeKind) error {
	if kind == "" {
		kind = ChimeToast
	}

	if sysPath := findSystemSound(p.goos, kind); sysPath != "" {
		if err := p.playAudioFile(ctx, sysPath); err == nil {
			return nil
		}
	}

	wavBytes, err := SynthesizeChimeWAV(kind)
	if err != nil {
		return fmt.Errorf("failed to synthesize %s chime: %w", kind, err)
	}

	tmpPath, err := writeTempWAV(wavBytes)
	if err != nil {
		return fmt.Errorf("failed to write temporary chime WAV: %w", err)
	}
	defer os.Remove(tmpPath)

	return p.playAudioFile(ctx, tmpPath)
}

func (p *DefaultSoundPlayer) playAudioFile(ctx context.Context, filePath string) error {
	playCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	switch p.goos {
	case "darwin":
		_, err := p.runner.Run(playCtx, "afplay", filePath)
		return err
	case "windows":
		script := fmt.Sprintf("(New-Object Media.SoundPlayer '%s').PlaySync()", escapeSingleQuotes(filePath))
		_, err := p.runner.Run(playCtx, "powershell", "-NoProfile", "-Command", script)
		return err
	default:
		return p.playLinuxAudio(playCtx, filePath)
	}
}

func (p *DefaultSoundPlayer) playLinuxAudio(ctx context.Context, filePath string) error {
	players := [][]string{
		{"pw-play", filePath},
		{"paplay", filePath},
		{"aplay", "-q", filePath},
		{"ffplay", "-nodisp", "-autoexit", "-loglevel", "quiet", filePath},
	}

	var errs []error
	for _, cmd := range players {
		if _, err := exec.LookPath(cmd[0]); err != nil {
			continue
		}
		if _, err := p.runner.Run(ctx, cmd[0], cmd[1:]...); err == nil {
			return nil
		} else {
			errs = append(errs, fmt.Errorf("%s: %w", cmd[0], err))
		}
	}
	if len(errs) == 0 {
		return errors.New("no supported Linux audio player found (pw-play, paplay, aplay, ffplay)")
	}
	return errors.Join(errs...)
}

func findSystemSound(goos string, kind ChimeKind) string {
	if goos != "linux" {
		return ""
	}
	candidates := []string{
		"/usr/share/sounds/freedesktop/stereo/message-new-instant.oga",
		"/usr/share/sounds/freedesktop/stereo/bell.oga",
	}
	if kind == ChimeAlarm {
		candidates = []string{
			"/usr/share/sounds/freedesktop/stereo/alarm-clock-elapsed.oga",
			"/usr/share/sounds/freedesktop/stereo/complete.oga",
			"/usr/share/sounds/freedesktop/stereo/bell.oga",
		}
	}
	for _, path := range candidates {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path
		}
	}
	return ""
}

func writeTempWAV(data []byte) (string, error) {
	tmp, err := os.CreateTemp("", "assistant_chime_*.wav")
	if err != nil {
		return "", err
	}
	path := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(path)
		return "", err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return path, nil
}
