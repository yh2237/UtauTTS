package world

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/yh2237/UtauTTS/internal/render/base"
	"github.com/yh2237/UtauTTS/internal/render/flags"
	"github.com/yh2237/UtauTTS/internal/wavfile"
	"github.com/yh2237/UtauTTS/internal/worldrender"
)

// nilなら計測ログを出さない。
var Trace func(message string)

func traceMark(start *time.Time, label string) {
	if Trace == nil {
		return
	}
	now := time.Now()
	Trace(fmt.Sprintf("%s: %.1fms", label, float64(now.Sub(*start).Microseconds())/1000))
	*start = now
}

const worldFrameMS = worldrender.FramePeriodMS

type Renderer struct{}

var _ base.WorldRenderer = Renderer{}

func (Renderer) ID() string { return base.RendererWorld }

func (Renderer) Info() base.RendererInfo {
	return base.RendererInfo{
		ID:          base.RendererWorld,
		DisplayName: "UtauTTS WORLD",
		Available:   true,
		Flags:       Descriptors(),
	}
}

func (Renderer) FlagDescriptors() []flags.Descriptor { return Descriptors() }

func (Renderer) Render(timing *base.WorldPhrase, cfg base.WorldConfig) (*base.WorldOutput, error) {
	started := time.Now()
	worldEnginePath, err := resolveWorldEngine(cfg.WorldEnginePath)
	if err != nil {
		return nil, err
	}
	// 一時ファイルは合成ごとに隔離する。
	tempDir, err := os.MkdirTemp("", "utautts-world-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tempDir)
	normalizedSources, err := normalizeWorldSources(timing, tempDir)
	if err != nil {
		return nil, err
	}
	phrase := worldrender.Phrase{
		SampleRate: timing.SampleRate,
		F0Curve:    timing.F0.Hz,
		TimingWarp: timing.TimingWarp,
		Flags:      buildWorldFrameFlags(timing),
		Levels:     timing.Levels,
	}
	units := worldUnitBuilder{
		timing:            timing,
		normalizedSources: normalizedSources,
	}
	for i := range timing.Phones {
		if timing.Phones[i].Silent {
			continue
		}
		item, err := units.build(i)
		if err != nil {
			return nil, err
		}
		phrase.Units = append(phrase.Units, item)
	}
	traceMark(&started, "units")
	out, err := renderPhrase(cfg, phrase, worldEnginePath, &started)
	if err != nil {
		return nil, err
	}
	pcm := out.Audio
	minimumSamples := base.MsToFrames(timing.OutputDurationMS, pcm.SampleRate) * pcm.Channels
	if len(pcm.Data) < minimumSamples {
		pcm.Data = append(pcm.Data, make([]int16, minimumSamples-len(pcm.Data))...)
	}
	return out, nil
}

func normalizeWorldSources(phrase *base.WorldPhrase, tempDir string) (map[string]string, error) {
	cache, sampleRate := phrase.Cache, phrase.SampleRate
	normalizedSources := make(map[string]string)
	for index := range phrase.Phones {
		unit := &phrase.Phones[index]
		if unit.Silent {
			continue
		}
		if _, ok := normalizedSources[unit.Path]; ok {
			continue
		}
		mono, err := cache.LoadMono(unit.Path)
		if err != nil {
			return nil, fmt.Errorf("read unit %q: %w", unit.Alias, err)
		}
		if mono.SampleRate == sampleRate {
			continue
		}
		resampled, err := cache.LoadNormalized(unit.Path, sampleRate)
		if err != nil {
			return nil, fmt.Errorf("normalize unit %q to %d Hz: %w", unit.Alias, sampleRate, err)
		}
		tempPath := filepath.Join(tempDir, fmt.Sprintf("resampled-%d.wav", index))
		if err := wavfile.Write(tempPath, resampled); err != nil {
			return nil, fmt.Errorf("write resampled unit %q: %w", unit.Alias, err)
		}
		normalizedSources[unit.Path] = tempPath
	}
	return normalizedSources, nil
}

type worldUnitBuilder struct {
	timing            *base.WorldPhrase
	normalizedSources map[string]string
}

func (b worldUnitBuilder) build(i int) (worldrender.Unit, error) {
	phone := &b.timing.Phones[i]
	proc := &b.timing.Processing[i]
	envelopePoints := phone.Envelope
	requiredLength := base.RoundRequiredLengthMS(proc.RequiredLengthMS)
	if proc.NeverFaster {
		duration, err := b.sourceDurationMS(phone)
		if err != nil {
			return worldrender.Unit{}, err
		}
		requiredLength = max(requiredLength, duration)
	}
	originalSource := phone.Path
	source, frqPath := originalSource, findFRQPath(originalSource)
	if normalized, ok := b.normalizedSources[phone.Path]; ok {
		source = normalized
		frqPath = ""
	}
	lengthMS := envelopePoints[4].XMS - envelopePoints[0].XMS
	fadeInMS := envelopePoints[1].XMS - envelopePoints[0].XMS
	// 解析キャッシュは変換前の原音と既定の音量で引く。
	cacheKey := worldAnalysisCacheKey(originalSource, frqPath, phone.Input.OffsetMS, phone.Input.CutoffMS)
	cacheKey += fmt.Sprintf("|fs=%d", b.timing.SampleRate)
	speech := proc.Speech
	item := worldrender.Unit{
		Speech: speech, LegacyMix: b.timing.LegacyMix, GapRepair: proc.GapRepair,
		CacheKey: cacheKey,
		Source:   source, FRQPath: frqPath, PositionMS: phone.PositionMS, SkipMS: proc.SkipMS,
		LengthMS: lengthMS, FadeInMS: fadeInMS,
		FadeOutMS: proc.FadeOutMS, OffsetMS: phone.Input.OffsetMS, RequiredLengthMS: requiredLength,
		ConsonantMS: phone.Input.FixedMS, CutoffMS: phone.Input.CutoffMS, ConsonantVelocity: 100,
		Volume: phone.Volume, VolumeSet: true, EnergyFactor: proc.EnergyFactor,
		Pan: float64(phone.Pan), Envelope: envelopePoints,
	}
	if speech != nil && (proc.Legato || len(speech.Anchors) > 0) {
		duration, err := b.sourceDurationMS(phone)
		if err != nil {
			return worldrender.Unit{}, err
		}
		adjusted := *speech
		if proc.Legato {
			adjusted.Anchors = singleCVLegatoAnchors(speech.SourceOnsetMS, speech.TargetOnsetMS, requiredLength, duration)
		} else if last := len(speech.Anchors) - 1; speech.Anchors[last].SourceMS > duration {
			adjusted.Anchors = slices.Clone(speech.Anchors)
			adjusted.Anchors[last].SourceMS = duration
		}
		item.Speech = &adjusted
	}
	return item, nil
}

// offsetから右ブランクまでの長さ(ms)。
func (b worldUnitBuilder) sourceDurationMS(phone *base.RenderPhone) (float64, error) {
	mono, err := b.timing.Cache.LoadMono(phone.Path)
	if err != nil {
		return 0, err
	}
	sourceDuration := float64(len(mono.Data)/mono.Channels) * 1000 / float64(mono.SampleRate)
	return min(sourceDuration, worldrender.SourceEndMS(sourceDuration, phone.Input.OffsetMS, phone.Input.CutoffMS)) - phone.Input.OffsetMS, nil
}

func renderPhrase(cfg base.WorldConfig, phrase worldrender.Phrase, enginePath string, started *time.Time) (*base.WorldOutput, error) {
	ctx := cfg.Context
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	pcm, speechResults, err := renderWorld(ctx, phrase, enginePath)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, fmt.Errorf("WORLD render canceled: %w", ctxErr)
		}
		return nil, fmt.Errorf("WORLD render failed: %w", err)
	}
	traceMark(started, "world")
	return &base.WorldOutput{Audio: pcm, Speech: speechResults}, nil
}

func findFRQPath(wavPath string) string {
	extension := filepath.Ext(wavPath)
	candidates := []string{
		strings.TrimSuffix(wavPath, extension) + "_wav.frq",
		strings.TrimSuffix(wavPath, extension) + ".frq",
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}

func resolveWorldEngine(configured string) (string, error) {
	if isWasm() {
		return configured, nil
	}
	if configured == "" {
		return "", errors.New("UtauTTS WORLD engine was not found in runtime")
	}
	if _, err := os.Stat(configured); err != nil {
		return "", fmt.Errorf("UtauTTS WORLD engine %q: %w", configured, err)
	}
	return configured, nil
}

func worldAnalysisCacheKey(source, frqPath string, offsetMS, cutoffMS float64) string {
	identity := func(path string) string {
		if path == "" {
			return ""
		}
		info, err := os.Stat(path)
		if err != nil {
			return path
		}
		return fmt.Sprintf("%s:%d:%d", path, info.Size(), info.ModTime().UnixNano())
	}
	return fmt.Sprintf("%s|%s|%.6f|%.6f",
		identity(source), identity(frqPath), offsetMS, cutoffMS)
}
