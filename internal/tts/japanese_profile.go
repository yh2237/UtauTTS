package tts

import (
	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/prosody"
	"github.com/yh2237/UtauTTS/internal/render"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

type japaneseProfile struct{}

func (japaneseProfile) Language() string { return linguistics.LanguageJapanese }

func (japaneseProfile) SupportsStretchAdapt() bool { return true }

func (japaneseProfile) LevelsSourcePitch() bool { return false }

func (japaneseProfile) SingleCV(selections []voicebank.Selection) bool {
	return voicebank.IsSingleCVSelections(selections)
}

func (japaneseProfile) InnerPauseFactors() map[string]float64 { return nil }

func (japaneseProfile) PhoneTiming(_ Config, morae []linguistics.Mora, singleCV bool) ([][]float64, string) {
	if !singleCV {
		return nil, ""
	}
	japaneseSpeechPhones(morae)
	return languagePhoneWeights(morae), "language-phone-v1"
}

func (japaneseProfile) PhoneLengthsMS(Config, []linguistics.Mora) ([][]float64, error) {
	return nil, nil
}

func (japaneseProfile) PhoneLevelsDB(Config, []linguistics.Mora) []float64 { return nil }

func (japaneseProfile) AdjustPredictions(cfg Config, model *prosody.Model, morae []linguistics.Mora, predictions []prosody.Prediction, features []prosody.FeatureFrame) ([]prosody.Prediction, error) {
	if model != nil && model.HasMoraDuration() {
		return predictions, nil
	}
	if cfg.ProsodyPitchOnly {
		return predictions, nil
	}
	return applyJapaneseContextDuration(cfg, morae, features, predictions, finalPhraseIsQuestion(cfg.Text)), nil
}

func (japaneseProfile) DefaultPitchCurve(_ Config, _ []linguistics.Mora, _ []prosody.MoraTiming, _ float64, _ bool) (*render.PitchCurve, error) {
	return nil, nil
}

func (japaneseProfile) ApplyBoundaryTone(cfg Config, curve *render.PitchCurve, durationMS float64, question bool) *render.PitchCurve {
	if !cfg.BoundaryTone {
		return curve
	}
	return applyBoundaryTone(curve, durationMS, question, cfg.BoundaryToneStrength)
}

func (japaneseProfile) EnvelopeTarget(Config) (render.EnvelopeTarget, error) { return nil, nil }

func japaneseSpeechPhones(morae []linguistics.Mora) {
	for i := range morae {
		m := &morae[i]
		if m.Pause {
			continue
		}
		m.Language = linguistics.LanguageJapanese
		m.Phones = nil
		if m.Consonant != "" && m.Vowel != "n" && m.Vowel != "cl" {
			m.Phones = append(m.Phones, linguistics.Phone{Symbol: m.Consonant, Role: "onset"})
		}
		m.Phones = append(m.Phones, linguistics.Phone{Symbol: m.Vowel, Role: "nucleus"})
	}
}
