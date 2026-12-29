package tts

import (
	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/prosody"
	"github.com/yh2237/UtauTTS/internal/render"
)

type japaneseProfile struct{ defaultWaveformProfile }

func (japaneseProfile) Language() string { return linguistics.LanguageJapanese }

func (japaneseProfile) Placement(u linguistics.Utterance) plan.Placement {
	if u.Phonemizer == linguistics.PhonemizerJapanese {
		return plan.PlaceByMora
	}
	return plan.PlaceByPhoneSpan
}

func (japaneseProfile) AdjustPredictions(cfg Config, model *prosody.Model, morae []linguistics.Mora, predictions []prosody.Prediction, features []prosody.FeatureFrame, _ [][]float64) []prosody.Prediction {
	if model != nil && model.HasMoraDuration() {
		return predictions
	}
	if cfg.ProsodyPitchOnly {
		return predictions
	}
	return applyJapaneseContextDuration(cfg, morae, features, predictions, finalPhraseIsQuestion(cfg.Text))
}

func (japaneseProfile) ApplyBoundaryTone(cfg Config, curve *render.PitchCurve, durationMS float64, question bool) *render.PitchCurve {
	if !cfg.BoundaryTone {
		return curve
	}
	return applyBoundaryTone(curve, durationMS, question, cfg.BoundaryToneStrength)
}
