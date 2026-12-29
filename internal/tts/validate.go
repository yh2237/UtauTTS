package tts

import (
	"fmt"
	"math"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/settings"
)

const MaxOutputDurationMS = 600000

func validateConfig(cfg Config) error {
	finite := map[string]float64{
		"mora_duration_ms":          cfg.MoraDurationMS,
		"pause_duration_ms":         cfg.PauseDurationMS,
		"release_ms":                cfg.ReleaseMS,
		"leading_preutterance_ms":   cfg.LeadingPreutteranceMS,
		"intonation_strength":       cfg.IntonationStrength,
		"context_duration_strength": cfg.ContextDurationStrength,
		"boundary_tone_strength":    cfg.BoundaryToneStrength,
		"stretch_adapt_strength":    cfg.StretchAdaptStrength,
		"pause_context_strength":    cfg.PauseContextStrength,
	}
	for name, value := range finite {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return fmt.Errorf("%s must be finite, got %v", name, value)
		}
	}
	for index, factor := range cfg.PitchFactors {
		if math.IsNaN(factor) || math.IsInf(factor, 0) {
			return fmt.Errorf("pitch factors: value %d must be finite, got %v", index, factor)
		}
	}
	for index, duration := range cfg.MoraDurationsMS {
		if math.IsNaN(duration) || math.IsInf(duration, 0) {
			return fmt.Errorf("mora durations: value %d must be finite, got %v", index, duration)
		}
		if duration < 0 || duration > settings.MaxPauseDurationMS {
			return fmt.Errorf("mora durations: value %d must be between 0 and %d, got %v", index, settings.MaxPauseDurationMS, duration)
		}
	}
	const minMoraMS = float64(settings.MinMoraDurationMS)
	if cfg.MoraDurationMS < 0 || cfg.MoraDurationMS > settings.MaxMoraDurationMS ||
		cfg.MoraDurationMS > 0 && cfg.MoraDurationMS < minMoraMS {
		return fmt.Errorf("mora_duration_ms must be 0 or between %g and %d, got %v", minMoraMS, settings.MaxMoraDurationMS, cfg.MoraDurationMS)
	}
	if cfg.PauseDurationMS < 0 || cfg.PauseDurationMS > settings.MaxPauseDurationMS {
		return fmt.Errorf("pause_duration_ms must be between 0 and %d, got %v", settings.MaxPauseDurationMS, cfg.PauseDurationMS)
	}
	if cfg.ReleaseMS < 0 || cfg.ReleaseMS > settings.MaxReleaseMS {
		return fmt.Errorf("release_ms must be between 0 and %d, got %v", settings.MaxReleaseMS, cfg.ReleaseMS)
	}
	if cfg.LeadingPreutteranceMS < 0 || cfg.LeadingPreutteranceMS > settings.MaxLeadingPreutteranceMS {
		return fmt.Errorf("leading_preutterance_ms must be between 0 and %d, got %v", settings.MaxLeadingPreutteranceMS, cfg.LeadingPreutteranceMS)
	}
	for name, value := range map[string]float64{
		"context_duration_strength": cfg.ContextDurationStrength,
		"boundary_tone_strength":    cfg.BoundaryToneStrength,
		"stretch_adapt_strength":    cfg.StretchAdaptStrength,
		"pause_context_strength":    cfg.PauseContextStrength,
	} {
		if value < 0 || value > settings.MaxCorrectionStrength {
			return fmt.Errorf("%s must be between 0 and %d, got %v", name, settings.MaxCorrectionStrength, value)
		}
	}
	if cfg.IntonationStrength < 0 || cfg.IntonationStrength > settings.MaxIntonationStrength {
		return fmt.Errorf("intonation_strength must be between 0 and %.0f, got %v", settings.MaxIntonationStrength, cfg.IntonationStrength)
	}
	return nil
}

func validateMoraDurations(durations []float64, morae []linguistics.Mora) error {
	for index := range min(len(durations), len(morae)) {
		if !morae[index].Pause && durations[index] > settings.MaxMoraDurationMS {
			return fmt.Errorf("mora durations: value %d must be between 0 and %d, got %v", index, settings.MaxMoraDurationMS, durations[index])
		}
	}
	return nil
}
