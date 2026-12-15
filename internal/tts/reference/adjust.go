package reference

import (
	"fmt"
	"math"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/tts"
)

// moraAdjustRampMSは、隣のモーラと値が違うときに、境界の前後でなめらかにつなぐ長さ。
const moraAdjustRampMS = 20.0

// referenceUnitAdjustmentsは、拡張編集のPIT（pitch_factor）、VOL（resampler_volume・energy_factor）、PANを、
// モーラの番号ごとのセント、音量の倍率、パンにする。参照照合の音素は休止でないモーラの順に並ぶ。
func referenceUnitAdjustments(cfg tts.Config, morae []linguistics.Mora) (map[int]float64, map[int]float64, map[int]float64, error) {
	if err := plan.ValidateUnitOverrides(cfg.UnitOverrides); err != nil {
		return nil, nil, nil, err
	}
	units := make([]int, 0, len(morae))
	unitIndexByMora := make(map[int]int, len(morae))
	for index, mora := range morae {
		if !mora.Pause {
			unitIndexByMora[index] = len(units)
			units = append(units, index)
		}
	}
	cents, gain, pan := map[int]float64{}, map[int]float64{}, map[int]float64{}
	seen := make(map[int]bool, len(units))
	for overrideIndex, override := range cfg.UnitOverrides {
		if field := unsupportedReferenceOverrideField(override); field != "" {
			return nil, nil, nil, fmt.Errorf("unit override %d uses %s, which reference matching does not support", overrideIndex, field)
		}
		var mora, unitIndex int
		if override.Position != nil {
			if *override.Position < 0 || override.Ordinal < 0 {
				return nil, nil, nil, fmt.Errorf("unit override position %d/%d is out of range", *override.Position, override.Ordinal)
			}
			// 参照照合の原音はモーラ1つにつき1つ。
			if override.TargetRole() != "mora" || override.Ordinal != 0 || *override.Position >= len(morae) || morae[*override.Position].Pause {
				continue
			}
			mora = *override.Position
			unitIndex = unitIndexByMora[mora]
		} else {
			if override.Index < 0 || override.Index >= len(units) {
				return nil, nil, nil, fmt.Errorf("unit override index %d is outside 0..%d", override.Index, len(units)-1)
			}
			unitIndex = override.Index
			mora = units[unitIndex]
		}
		if seen[unitIndex] {
			return nil, nil, nil, fmt.Errorf("duplicate unit override for unit %d", unitIndex)
		}
		seen[unitIndex] = true
		if override.PitchFactor != nil {
			cents[mora] = 1200 * math.Log2(*override.PitchFactor)
		}
		factor := 1.0
		if override.ResamplerVolume != nil {
			factor *= float64(*override.ResamplerVolume) / 100
		}
		if override.EnergyFactor != nil {
			factor *= *override.EnergyFactor
		}
		if override.ResamplerVolume != nil || override.EnergyFactor != nil {
			gain[mora] = factor
		}
		if override.Pan != nil {
			pan[mora] = float64(*override.Pan)
		}
	}
	return cents, gain, pan, nil
}

func unsupportedReferenceOverrideField(override plan.UnitOverride) string {
	switch {
	case override.OffsetMS != nil:
		return "offset_ms"
	case override.CutoffMS != nil:
		return "cutoff_ms"
	case override.ConsonantMS != nil:
		return "consonant_ms"
	case override.PreutteranceMS != nil:
		return "preutterance_ms"
	case override.OverlapMS != nil:
		return "overlap_ms"
	case override.Flags != nil:
		return "flags"
	}
	return ""
}

func moraPanSegments(morae []linguistics.Mora, durations []float64, pan map[int]float64, leadingMS float64) []tts.PanSegment {
	var segments []tts.PanSegment
	cursor := leadingMS
	for index, mora := range morae {
		if !mora.Pause {
			segments = append(segments, tts.PanSegment{StartMS: cursor, Pan: pan[index]})
		}
		cursor += durations[index]
	}
	return segments
}

// moraEnvelopeは、最初のモーラの始まりからのミリ秒ごとに、モーラの値を返す関数を作る。
// 値のないモーラはneutral。境界の前後moraAdjustRampMS/2は、両側の値を直線でつなぐ。
func moraEnvelope(durations []float64, values map[int]float64, neutral float64) func(float64) float64 {
	if len(values) == 0 {
		return nil
	}
	starts := make([]float64, len(durations)+1)
	for i, d := range durations {
		starts[i+1] = starts[i] + d
	}
	value := func(i int) float64 {
		if v, ok := values[i]; ok {
			return v
		}
		return neutral
	}
	return func(ms float64) float64 {
		i := 0
		for i+1 < len(durations) && ms >= starts[i+1] {
			i++
		}
		current := value(i)
		half := moraAdjustRampMS / 2
		if i+1 < len(durations) && ms > starts[i+1]-half {
			t := (ms - (starts[i+1] - half)) / moraAdjustRampMS
			return current + (value(i+1)-current)*t
		}
		if i > 0 && ms < starts[i]+half {
			t := (ms - (starts[i] - half)) / moraAdjustRampMS
			return value(i-1) + (current-value(i-1))*t
		}
		return current
	}
}
