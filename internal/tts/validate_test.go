package tts

import (
	"math"
	"testing"

	"github.com/yh2237/UtauTTS/internal/settings"
)

func TestValidateConfigRejectsUnboundedValues(t *testing.T) {
	for name, cfg := range map[string]Config{
		"release":           {ReleaseMS: 1e15},
		"mora duration":     {MoraDurationMS: 5000},
		"manual mora":       {MoraDurationsMS: []float64{1e15}},
		"pause":             {PauseDurationMS: 1e15},
		"leading":           {LeadingPreutteranceMS: 1e15},
		"context strength":  {ContextDurationStrength: 1e300},
		"boundary strength": {BoundaryToneStrength: math.Inf(1)},
	} {
		if err := validateConfig(cfg); err == nil {
			t.Fatalf("%s: unbounded config accepted", name)
		}
	}
}

func TestValidateConfigAcceptsBoundaryValues(t *testing.T) {
	cfg := Config{
		MoraDurationMS:          settings.MaxMoraDurationMS,
		PauseDurationMS:         settings.MaxPauseDurationMS,
		ReleaseMS:               settings.MaxReleaseMS,
		LeadingPreutteranceMS:   settings.MaxLeadingPreutteranceMS,
		ContextDurationStrength: settings.MaxCorrectionStrength,
		IntonationStrength:      settings.MaxIntonationStrength,
	}
	if err := validateConfig(cfg); err != nil {
		t.Fatal(err)
	}
}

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

func TestValidateConfigRejectsMoraDurationBelowSettingMinimum(t *testing.T) {
	if err := validateConfig(Config{MoraDurationMS: 10}); err == nil {
		t.Fatal("mora duration below the setting minimum was accepted")
	}
	if err := validateConfig(Config{MoraDurationMS: 0}); err != nil {
		t.Fatalf("zero mora duration should select the default: %v", err)
	}
}
