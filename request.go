package utautts

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/yh2237/UtauTTS/internal/settings"
	"github.com/yh2237/UtauTTS/internal/synth"
)

func (r Request) internal() (synth.Request, error) {
	if strings.TrimSpace(r.Text) == "" && strings.TrimSpace(r.Reading) == "" {
		return synth.Request{}, fmt.Errorf("%w: text or reading is required", ErrInvalidRequest)
	}
	input := r.Options.apply(synth.DefaultRequest())
	input.Text, input.Reading, input.Language, input.Phonemizer = r.Text, r.Reading, r.Language, r.Phonemizer
	input.VoicebankID, input.ModelID = r.VoicebankID, r.ModelID
	input.Tone, input.Color = r.Tone, r.Color
	input.Method = r.Method
	input.Renderer, input.Resampler, input.Wavtool, input.Flags = r.Renderer, r.Resampler, r.Wavtool, r.Flags
	for _, entry := range r.Dictionary {
		if entry.Surface == "" || entry.Reading == "" {
			return synth.Request{}, fmt.Errorf("%w: dictionary surface and reading are required", ErrInvalidRequest)
		}
		input.Dictionary = append(input.Dictionary, synth.DictionaryEntry{Surface: entry.Surface, Reading: entry.Reading})
	}
	numbers := []struct {
		id    string
		value *float64
	}{
		{"mora_duration_ms", r.Options.MoraDurationMS},
		{"pause_duration_ms", r.Options.PauseDurationMS},
		{"intonation_strength", r.Options.IntonationStrength},
	}
	for _, option := range numbers {
		if option.value == nil {
			continue
		}
		// 直下の数値と同じく、整数でない値も受け付ける。
		setting, _ := settings.Lookup(option.id)
		if value := *option.value; math.IsNaN(value) || math.IsInf(value, 0) ||
			setting.Min != nil && value < *setting.Min || setting.Max != nil && value > *setting.Max {
			return synth.Request{}, fmt.Errorf("%w: %s is outside the supported range", ErrInvalidRequest, option.id)
		}
	}
	if r.Options.ReleaseMS != nil {
		if value := *r.Options.ReleaseMS; math.IsNaN(value) || math.IsInf(value, 0) || value < 0 {
			return synth.Request{}, fmt.Errorf("%w: release_ms is outside the supported range", ErrInvalidRequest)
		}
	}
	input.Settings = make(map[string]json.RawMessage, len(r.Settings))
	for id, raw := range r.Settings {
		switch id {
		case "mora_duration_ms", "pause_duration_ms", "intonation_strength", "release_ms", "apply_pitch",
			"context_duration", "boundary_tone", "stretch_adapt", "pause_context":
			return synth.Request{}, fmt.Errorf("%w: %s belongs in Options", ErrInvalidRequest, id)
		}
		if !json.Valid(raw) || strings.TrimSpace(string(raw)) == "null" {
			return synth.Request{}, fmt.Errorf("%w: setting %q must contain a non-null JSON value", ErrInvalidRequest, id)
		}
		setting, known := settings.Lookup(id)
		if !known {
			return synth.Request{}, fmt.Errorf("%w: unknown setting %q", ErrInvalidRequest, id)
		}
		if _, err := setting.Decode(raw); err != nil {
			return synth.Request{}, fmt.Errorf("%w: %v", ErrInvalidRequest, err)
		}
		input.Settings[id] = append(json.RawMessage(nil), raw...)
	}
	return input, nil
}

func (options Options) apply(input synth.Request) synth.Request {
	for _, option := range []struct{ value, target *float64 }{
		{options.MoraDurationMS, &input.MoraDurationMS},
		{options.PauseDurationMS, &input.PauseDurationMS},
		{options.IntonationStrength, &input.IntonationStrength},
		{options.ReleaseMS, &input.ReleaseMS},
	} {
		if option.value != nil {
			*option.target = *option.value
		}
	}
	if options.PauseDurationMS != nil {
		input.PauseDurationSet = true
	}
	if options.ReleaseMS != nil {
		input.ReleaseSet = true
	}
	for _, option := range []struct{ value, target *bool }{
		{options.ApplyPitch, &input.ApplyPitch}, {options.ContextDuration, &input.ContextDuration},
		{options.BoundaryTone, &input.BoundaryTone}, {options.StretchAdapt, &input.StretchAdapt},
		{options.PauseContext, &input.PauseContext},
	} {
		if option.value != nil {
			*option.target = *option.value
		}
	}
	return input
}
