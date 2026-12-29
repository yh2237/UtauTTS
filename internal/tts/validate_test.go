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

func TestValidateConfigRejectsMoraDurationBelowSettingMinimum(t *testing.T) {
	if err := validateConfig(Config{MoraDurationMS: 10}); err == nil {
		t.Fatal("mora duration below the setting minimum was accepted")
	}
	if err := validateConfig(Config{MoraDurationMS: 0}); err != nil {
		t.Fatalf("zero mora duration should select the default: %v", err)
	}
}
