package tts

import (
	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/render"
	"github.com/yh2237/UtauTTS/internal/settings"
)

// ResolveConfigは、既定値と方式・レンダラー・言語による適用を決めてから範囲を確かめる。
func ResolveConfig(cfg Config) (Config, error) {
	cfg.Renderer = settings.NormalizeRenderer(cfg.Renderer)
	settleDefaults(&cfg)
	if !cfg.ReleaseSet && cfg.ReleaseMS == 0 {
		cfg.ReleaseMS = render.DefaultReleaseMS
	}
	if err := validateConfig(cfg); err != nil {
		return Config{}, err
	}
	if cfg.MoraDurationMS <= 0 {
		cfg.MoraDurationMS = settings.Number("mora_duration_ms")
	}
	if cfg.PauseDurationMS <= 0 && !cfg.PauseDurationSet {
		if setting, ok := settings.Lookup("pause_duration_ms"); !ok || setting.AppliesTo(cfg.Method, cfg.Renderer, linguistics.NormalizeLanguage(cfg.Language)) {
			cfg.PauseDurationMS = settings.Number("pause_duration_ms")
		}
	}
	return cfg, nil
}

func settleDefaults(cfg *Config) {
	for _, strength := range []struct {
		id    string
		value *float64
	}{
		{"context_duration_strength", &cfg.ContextDurationStrength},
		{"boundary_tone_strength", &cfg.BoundaryToneStrength},
		{"stretch_adapt_strength", &cfg.StretchAdaptStrength},
		{"pause_context_strength", &cfg.PauseContextStrength},
	} {
		if *strength.value == 0 {
			*strength.value = settings.Number(strength.id)
		}
	}
	normalized := linguistics.NormalizeLanguage(cfg.Language)
	for _, target := range []struct {
		id    string
		value *bool
	}{
		{"boundary_tone", &cfg.BoundaryTone},
		{"stretch_adapt", &cfg.StretchAdapt},
		{"context_duration", &cfg.ContextDuration},
		{"pause_context", &cfg.PauseContext},
		{"pronunciation_correction", &cfg.PronunciationCorrection},
		{"timing_warp", &cfg.TimingWarp},
		{"microprosody", &cfg.Microprosody},
	} {
		setting, ok := settings.Lookup(target.id)
		if ok && !setting.AppliesTo(cfg.Method, cfg.Renderer, normalized) {
			*target.value = false
		}
	}
	if setting, ok := settings.Lookup("pause_duration_ms"); ok && !setting.AppliesTo(cfg.Method, cfg.Renderer, normalized) {
		cfg.PauseDurationMS = 0
		cfg.PauseDurationSet = false
	}
	if setting, ok := settings.Lookup("leading_preutterance_ms"); ok && !setting.AppliesTo(cfg.Method, cfg.Renderer, normalized) {
		cfg.LeadingPreutteranceMS = 0
	}
}
