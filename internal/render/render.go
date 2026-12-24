package render

import (
	"errors"
	"fmt"
	"math"

	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/render/base"
	"github.com/yh2237/UtauTTS/internal/render/flags"
	"github.com/yh2237/UtauTTS/internal/settings"
	"github.com/yh2237/UtauTTS/internal/spectralenvelope"
	"github.com/yh2237/audiodsp/wav"
)

func renderMutable(synthesisPlan *plan.Plan, cfg Config) (*wav.PCM, error) {
	cfg, err := normalizeConfig(cfg)
	if err != nil {
		return nil, err
	}
	if base.TestRenderer != nil {
		base.ApplyEffectiveUnitFlags(synthesisPlan, cfg.Flags, nil)
		return base.TestRenderer(synthesisPlan, cfg)
	}
	renderer, err := registryOf(cfg).Lookup(cfg.Renderer)
	if err != nil {
		return nil, err
	}
	return base.RenderPlan(renderer, synthesisPlan, cfg)
}

func MeasureEnvelope(synthesisPlan *plan.Plan, cfg Config) (spectralenvelope.Track, error) {
	cfg, err := normalizeConfig(cfg)
	if err != nil {
		return spectralenvelope.Track{}, err
	}
	if base.TestRenderer != nil {
		return spectralenvelope.Track{}, errors.New("the test renderer has no spectral envelopes")
	}
	renderer, err := registryOf(cfg).Lookup(cfg.Renderer)
	if err != nil {
		return spectralenvelope.Track{}, err
	}
	return base.MeasureEnvelope(renderer, plan.Clone(synthesisPlan), cfg)
}

func normalizeConfig(cfg Config) (Config, error) {
	if err := base.ContextError(cfg.Context); err != nil {
		return Config{}, err
	}
	cfg.Renderer = settings.NormalizeRenderer(cfg.Renderer)
	for name, value := range map[string]float64{
		"release_ms":              cfg.ReleaseMS,
		"leading_preutterance_ms": cfg.LeadingPreutteranceMS,
		"intonation_strength":     cfg.IntonationStrength,
	} {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return Config{}, fmt.Errorf("%s must be finite, got %v", name, value)
		}
	}
	if cfg.ReleaseMS < 0 {
		return Config{}, fmt.Errorf("release_ms must be non-negative, got %v", cfg.ReleaseMS)
	}
	if cfg.LeadingPreutteranceMS < 0 {
		return Config{}, fmt.Errorf("leading_preutterance_ms must be non-negative, got %v", cfg.LeadingPreutteranceMS)
	}
	if !cfg.ReleaseSet && cfg.ReleaseMS == 0 {
		cfg.ReleaseMS = DefaultReleaseMS
	}
	if cfg.IntonationStrength < 0 || cfg.IntonationStrength > MaxIntonationStrength {
		return Config{}, fmt.Errorf("intonation_strength must be between 0 and %.0f, got %v", MaxIntonationStrength, cfg.IntonationStrength)
	}
	normalizedFlags, err := flags.Normalize(cfg.Flags)
	if err != nil {
		return Config{}, err
	}
	cfg.Flags = normalizedFlags
	if !cfg.ApplyPitch {
		cfg.IntonationStrength = 0
		cfg.PitchCurve = nil
	}
	if cfg.PitchCurve != nil {
		if cfg.PitchCurve.FrameMS < 0.1 || math.IsNaN(cfg.PitchCurve.FrameMS) || math.IsInf(cfg.PitchCurve.FrameMS, 0) || len(cfg.PitchCurve.Cents) == 0 {
			return Config{}, errors.New("pitch curve requires frame_ms >= 0.1 and at least one value")
		}
		for index, cents := range cfg.PitchCurve.Cents {
			if math.IsNaN(cents) || math.IsInf(cents, 0) {
				return Config{}, fmt.Errorf("pitch curve value %d is not finite", index)
			}
			if math.Abs(cents) > 4800 {
				return Config{}, fmt.Errorf("pitch curve value %d is outside the supported +/-4800 cent range", index)
			}
		}
	}
	return cfg, nil
}
