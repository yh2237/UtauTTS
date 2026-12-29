package entryinput

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"

	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/prosody"
	"github.com/yh2237/UtauTTS/internal/render"
	"github.com/yh2237/UtauTTS/internal/synth"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

// JSONRequestはCLI・HTTPの入力形式。編集・互換フィールドも同じ階層で受け取る。
type JSONRequest struct{ Fields }

type Fields struct {
	Text               string                     `json:"text"`
	Reading            string                     `json:"reading"`
	Language           string                     `json:"language"`
	Phonemizer         string                     `json:"phonemizer"`
	VoicebankID        string                     `json:"voicebank_id"`
	ModelID            string                     `json:"model_id"`
	Tone               string                     `json:"tone"`
	Color              string                     `json:"color"`
	Method             string                     `json:"method"`
	Renderer           string                     `json:"renderer"`
	Resampler          string                     `json:"resampler"`
	Wavtool            string                     `json:"wavtool"`
	Flags              string                     `json:"flags"`
	Dictionary         []synth.DictionaryEntry    `json:"dictionary"`
	MoraDurationMS     float64                    `json:"mora_duration_ms"`
	PauseDurationMS    float64                    `json:"pause_duration_ms"`
	IntonationStrength float64                    `json:"intonation_strength"`
	ApplyPitch         bool                       `json:"apply_pitch"`
	ContextDuration    bool                       `json:"context_duration"`
	BoundaryTone       bool                       `json:"boundary_tone"`
	StretchAdapt       bool                       `json:"stretch_adapt"`
	PauseContext       bool                       `json:"pause_context"`
	Settings           map[string]json.RawMessage `json:"settings,omitempty"`
	editingRequest
	compatibilityRequest
}

type editingRequest struct {
	MoraDurationsMS []float64                `json:"mora_durations_ms"`
	UnitOverrides   []plan.UnitOverride      `json:"unit_overrides"`
	ManualPitch     *prosody.ManualPitchFile `json:"manual_pitch"`
	PitchCurve      *render.PitchCurve       `json:"pitch_curve,omitempty"`
}

// 互換用の入力。settingsにも同じIDがあればそちらを優先する。
type compatibilityRequest struct {
	Kana                    string                `json:"kana"`
	ModelPath               string                `json:"model_path"`
	AliasPolicy             voicebank.AliasPolicy `json:"alias_policy"`
	LeadingPreutteranceMS   float64               `json:"leading_preutterance_ms"`
	ReleaseMS               float64               `json:"release_ms"`
	ReleaseSet              bool                  `json:"release_set"`
	ContextDurationStrength float64               `json:"context_duration_strength"`
	BoundaryToneStrength    float64               `json:"boundary_tone_strength"`
	StretchAdaptStrength    float64               `json:"stretch_adapt_strength"`
	PauseContextStrength    float64               `json:"pause_context_strength"`
}

func DefaultFields() Fields {
	defaults := synth.DefaultRequest()
	return Fields{
		MoraDurationMS: defaults.MoraDurationMS, PauseDurationMS: defaults.PauseDurationMS,
		IntonationStrength: defaults.IntonationStrength, ApplyPitch: defaults.ApplyPitch,
		ContextDuration: defaults.ContextDuration, BoundaryTone: defaults.BoundaryTone,
		StretchAdapt: defaults.StretchAdapt, PauseContext: defaults.PauseContext,
		compatibilityRequest: compatibilityRequest{
			ContextDurationStrength: defaults.ContextDurationStrength,
			BoundaryToneStrength:    defaults.BoundaryToneStrength,
			StretchAdaptStrength:    defaults.StretchAdaptStrength,
			PauseContextStrength:    defaults.PauseContextStrength,
		},
	}
}

func (request *JSONRequest) UnmarshalJSON(data []byte) error {
	decoded := DefaultFields()
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&decoded); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return errors.New("unexpected trailing JSON data")
	}
	request.Fields = decoded
	return nil
}

func (request Fields) ReadingOrKana() string {
	if request.Reading != "" {
		return request.Reading
	}
	return request.Kana
}

func (r Fields) InternalRequest() synth.Request {
	return synth.Request{
		Text: r.Text, Reading: r.ReadingOrKana(), Language: r.Language, Phonemizer: r.Phonemizer,
		VoicebankID: r.VoicebankID, ModelID: r.ModelID, ModelPath: r.ModelPath,
		Tone: r.Tone, Color: r.Color, Dictionary: r.Dictionary, Method: r.Method,
		RenderSettings: render.RenderSettings{Renderer: r.Renderer, Resampler: r.Resampler, Wavtool: r.Wavtool, Flags: r.Flags},
		AliasPolicy:    r.AliasPolicy, Settings: r.Settings,
		MoraDurationMS: r.MoraDurationMS, PauseDurationMS: r.PauseDurationMS, PauseDurationSet: true,
		LeadingPreutteranceMS: r.LeadingPreutteranceMS, ReleaseMS: r.ReleaseMS, ReleaseSet: r.ReleaseSet,
		IntonationStrength: r.IntonationStrength, ApplyPitch: r.ApplyPitch,
		ContextDuration: r.ContextDuration, ContextDurationStrength: r.ContextDurationStrength,
		BoundaryTone: r.BoundaryTone, BoundaryToneStrength: r.BoundaryToneStrength,
		StretchAdapt: r.StretchAdapt, StretchAdaptStrength: r.StretchAdaptStrength,
		PauseContext: r.PauseContext, PauseContextStrength: r.PauseContextStrength,
		MoraDurationsMS: r.MoraDurationsMS, UnitOverrides: r.UnitOverrides, ManualPitch: r.ManualPitch, PitchCurve: r.PitchCurve,
	}
}
