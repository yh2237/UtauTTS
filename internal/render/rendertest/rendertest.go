// Package rendertestは、WORLDのライブラリなしで合成の流れを確かめるテスト用の描画を登録する。
// テストでimportすると、既定の描画がこれに替わる。原音を音程も長さも変えずに並べる。
package rendertest

import (
	"errors"
	"fmt"
	"math"

	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/render/base"
	"github.com/yh2237/UtauTTS/internal/sourceaudio"
	"github.com/yh2237/UtauTTS/internal/voicebank"
	"github.com/yh2237/audiodsp/wav"
)

func init() {
	base.TestRenderer = renderConcat
}

func renderConcat(synthesisPlan *plan.Plan, cfg base.Config) (*wav.PCM, error) {
	if synthesisPlan == nil || len(synthesisPlan.Units) == 0 {
		return nil, errors.New("empty synthesis plan")
	}
	cache := base.NewSourceCache()
	sampleRate := 0
	var mix []float64
	for _, unit := range synthesisPlan.Units {
		if err := base.ContextError(cfg.Context); err != nil {
			return nil, err
		}
		if unit.Silent {
			continue
		}
		mono, err := cache.LoadMono(unit.Source)
		if err != nil {
			return nil, fmt.Errorf("read unit %q (%s): %w", unit.Alias, unit.Source, err)
		}
		if sampleRate == 0 {
			sampleRate = mono.SampleRate
		}
		if mono.SampleRate != sampleRate {
			if mono, err = cache.LoadNormalized(unit.Source, sampleRate); err != nil {
				return nil, fmt.Errorf("normalize unit %q: %w", unit.Alias, err)
			}
		}
		trimmed, err := sourceaudio.TrimPCM(mono, unit.OffsetMS, unit.CutoffMS)
		if err != nil {
			return nil, fmt.Errorf("trim unit %q: %w", unit.Alias, err)
		}
		wave := pcmFloats(trimmed.Data)
		start := max(0, msToFramesSigned(unit.NoteStartMS-unit.PreutteranceMS, sampleRate))
		length := min(len(wave), base.MsToFrames(unit.PreutteranceMS+unit.DurationMS, sampleRate))
		if end := start + length; end > len(mix) {
			mix = append(mix, make([]float64, end-len(mix))...)
		}
		for frame := range length {
			mix[start+frame] += wave[frame]
		}
	}
	if sampleRate == 0 {
		return nil, errors.New("render produced no samples")
	}
	if minimum := base.MsToFrames(synthesisPlan.DurationMS, sampleRate); len(mix) < minimum {
		mix = append(mix, make([]float64, minimum-len(mix))...)
	}
	for frame, value := range mix {
		mix[frame] = math.Max(-1, math.Min(1, value))
	}
	if frequency, ok := voicebank.ToneFrequency(synthesisPlan.Tone); ok && cfg.TargetF0 != nil {
		hz := make([]float64, int(math.Ceil(synthesisPlan.DurationMS/10))+1)
		for frame := range hz {
			hz[frame] = frequency
		}
		*cfg.TargetF0 = base.F0Track{FrameMS: 10, Hz: hz}
	}
	return &wav.PCM{SampleRate: sampleRate, Channels: 1, Data: floatPCM(mix)}, nil
}

func pcmFloats(data []int16) []float64 {
	result := make([]float64, len(data))
	for i, value := range data {
		result[i] = float64(value) / 32768
	}
	return result
}

func msToFramesSigned(ms float64, sampleRate int) int {
	return int(math.Round(ms * float64(sampleRate) / 1000))
}

func floatPCM(data []float64) []int16 {
	result := make([]int16, len(data))
	for i, value := range data {
		value = math.Max(-1, math.Min(1, value))
		result[i] = int16(math.Round(value * 32767))
	}
	return result
}
