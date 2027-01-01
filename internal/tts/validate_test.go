package tts

import (
	"math"
	"testing"

	"github.com/yh2237/UtauTTS/internal/settings"
)

func TestManualDurationLimitDependsOnPause(t *testing.T) {
	for _, test := range []struct {
		durations []float64
		valid     bool
	}{
		{[]float64{settings.MaxMoraDurationMS, settings.MaxPauseDurationMS, 100}, true},
		{[]float64{settings.MaxMoraDurationMS + 1}, false},
		{[]float64{100, settings.MaxPauseDurationMS + 1}, false},
	} {
		_, err := PredictProsody(Config{Language: "ja", Reading: "あ、い", MoraDurationsMS: test.durations})
		if (err == nil) != test.valid {
			t.Errorf("durations %v: err = %v", test.durations, err)
		}
	}
}

func TestResolveConfigLimits(t *testing.T) {
	for _, test := range []struct {
		name  string
		cfg   Config
		valid bool
	}{
		{"defaults", Config{}, true},
		{"upper limits", Config{
			MoraDurationMS:          settings.MaxMoraDurationMS,
			PauseDurationMS:         settings.MaxPauseDurationMS,
			ReleaseMS:               settings.MaxReleaseMS,
			LeadingPreutteranceMS:   settings.MaxLeadingPreutteranceMS,
			ContextDurationStrength: settings.MaxCorrectionStrength,
			IntonationStrength:      settings.MaxIntonationStrength,
		}, true},
		{"release", Config{ReleaseMS: settings.MaxReleaseMS + 1}, false},
		{"mora duration", Config{MoraDurationMS: settings.MaxMoraDurationMS + 1}, false},
		{"short mora duration", Config{MoraDurationMS: settings.MinMoraDurationMS - 1}, false},
		{"manual mora", Config{MoraDurationsMS: []float64{1e15}}, false},
		{"pause", Config{PauseDurationMS: settings.MaxPauseDurationMS + 1}, false},
		{"leading", Config{LeadingPreutteranceMS: settings.MaxLeadingPreutteranceMS + 1}, false},
		{"context strength", Config{ContextDurationStrength: 1e300}, false},
		{"boundary strength", Config{BoundaryToneStrength: math.Inf(1)}, false},
	} {
		if _, err := ResolveConfig(test.cfg); (err == nil) != test.valid {
			t.Errorf("%s: err = %v", test.name, err)
		}
	}
}
