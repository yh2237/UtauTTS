package tts

import (
	"strings"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/prosody"
)

// 読み上げの時間規則。C1データセットとJSUTの実測比から、低次元で
// 音源に依存しにくい特徴だけを使う。子音長や閉鎖の伸縮は原音側が持つため、
// ここではモーラ間の配分と句末・疑問文末・句頭だけを動かす。
const (
	japaneseContextMinFactor         = 0.45
	japaneseContextMaxFactor         = 1.5
	japaneseAccentPhraseEndFactor    = 1.12
	japanesePhraseFinalFactor        = 1.10 // 発話末（平叙文）
	japaneseClauseFinalFactor        = 1.08 // 休止の直前
	japaneseQuestionFinalFactor      = 1.45
	japanesePhraseStartFactor        = 0.95
	japaneseSokuonFactor             = 1.25
	japanesePreSokuonFactor          = 0.50
	japaneseContextBoundaryPresence  = 0.5 // 0/1特徴の真偽判定しきい値
	japaneseMinAdjustedContextFactor = 0.1
)

// 特徴がない、またはモーラ数と合わない場合でも、促音とその直前の配分だけは適用する。
func japaneseContextDurationFactors(morae []linguistics.Mora, features []prosody.FeatureFrame, question bool) []float64 {
	factors := make([]float64, len(morae))
	for i := range factors {
		factors[i] = 1
	}
	if len(morae) == 0 {
		return factors
	}
	hasFeatures := len(features) == len(morae) && hasJapaneseContextFeatures(features)
	for i, mora := range morae {
		if mora.Pause {
			continue
		}
		factor := 1.0
		switch {
		case isJapaneseSokuonMora(mora):
			factor *= japaneseSokuonFactor
		case i+1 < len(morae) && !morae[i+1].Pause && isJapaneseSokuonMora(morae[i+1]):
			factor *= japanesePreSokuonFactor
		case hasFeatures:
			feature := features[i]
			switch {
			case plan.IsUtteranceFinalMora(morae, i):
				if question {
					factor *= japaneseQuestionFinalFactor
				} else {
					factor *= japanesePhraseFinalFactor
				}
			case isPhraseFinalMora(morae, i):
				factor *= japaneseClauseFinalFactor
			case feature["accent_phrase_end"] >= japaneseContextBoundaryPresence:
				factor *= japaneseAccentPhraseEndFactor
			}
			if feature["accent_phrase_start"] >= japaneseContextBoundaryPresence {
				factor *= japanesePhraseStartFactor
			}
		}
		factors[i] = clampJapaneseContextFactor(factor)
	}
	return factors
}

func isJapaneseSokuonMora(mora linguistics.Mora) bool {
	return mora.Vowel == "cl" || mora.Text == "っ" || mora.Text == "ッ"
}

// 強度が0以下なら補正しない。
func applyJapaneseContextDuration(cfg Config, morae []linguistics.Mora, features []prosody.FeatureFrame, predictions []prosody.Prediction, question bool) []prosody.Prediction {
	if !cfg.ContextDuration {
		return predictions
	}
	strength := cfg.ContextDurationStrength
	if strength <= 0 {
		return predictions
	}
	strength = min(strength, MaxCorrectionStrength)
	if len(morae) == 0 {
		return predictions
	}
	if len(predictions) == 0 {
		predictions = make([]prosody.Prediction, len(morae))
		for i := range predictions {
			predictions[i] = prosody.Prediction{DurationFactor: 1, PitchFactor: 1, EnergyFactor: 1}
		}
	}
	factors := japaneseContextDurationFactors(morae, features, question)
	for i := range morae {
		if i >= len(predictions) {
			break
		}
		if factors[i] <= 0 {
			continue
		}
		adjusted := 1 + (factors[i]-1)*strength
		if adjusted < japaneseMinAdjustedContextFactor {
			adjusted = japaneseMinAdjustedContextFactor
		}
		predictions[i].DurationFactor *= adjusted
	}
	return predictions
}

func hasJapaneseContextFeatures(features []prosody.FeatureFrame) bool {
	for _, feature := range features {
		for key, value := range feature {
			if value < japaneseContextBoundaryPresence {
				continue
			}
			if strings.HasPrefix(key, "accent_") || strings.HasPrefix(key, "word_") ||
				strings.HasPrefix(key, "pos=") || strings.HasPrefix(key, "pos_group1=") {
				return true
			}
		}
	}
	return false
}

func isPhraseFinalMora(morae []linguistics.Mora, index int) bool {
	if index+1 >= len(morae) {
		return true
	}
	return morae[index+1].Pause
}

func clampJapaneseContextFactor(factor float64) float64 {
	if factor < japaneseContextMinFactor {
		return japaneseContextMinFactor
	}
	if factor > japaneseContextMaxFactor {
		return japaneseContextMaxFactor
	}
	return factor
}
