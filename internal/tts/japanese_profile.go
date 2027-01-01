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

func (japaneseProfile) PredictDurations(cfg Config, _ *prosody.Model, morae []linguistics.Mora, features []prosody.FeatureFrame, _ [][]float64) []prosody.Prediction {
	if cfg.ProsodyPitchOnly {
		return nil
	}
	return predictJapaneseContextDuration(cfg, morae, features, finalPhraseIsQuestion(cfg.Text))
}

func (japaneseProfile) ApplyBoundaryTone(cfg Config, curve *render.PitchCurve, durationMS float64, question bool) *render.PitchCurve {
	if !cfg.BoundaryTone {
		return curve
	}
	return applyBoundaryTone(curve, durationMS, question, cfg.BoundaryToneStrength)
}
