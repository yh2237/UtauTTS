package tts

import (
	"strings"

	"github.com/yh2237/UtauTTS/internal/g2p/en"
	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/prosody"
	"github.com/yh2237/UtauTTS/internal/render"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

type englishProfile struct{}

func (englishProfile) Language() string { return linguistics.LanguageEnglish }

func (englishProfile) SupportsStretchAdapt() bool { return false }

func (englishProfile) LevelsSourcePitch() bool { return true }

func (englishProfile) SingleCV([]voicebank.Selection) bool { return false }

func (englishProfile) InnerPauseFactors() map[string]float64 {
	return map[string]float64{
		linguistics.PauseKindComma:    1,
		linguistics.PauseKindPeriod:   2,
		linguistics.PauseKindQuestion: 2,
	}
}

func (englishProfile) PhoneTiming(_ Config, _ []linguistics.Mora, _ bool) ([][]float64, string) {
	return nil, ""
}

func (englishProfile) PhoneLengthsMS(cfg Config, morae []linguistics.Mora) [][]float64 {
	if isEnglishPhoneGranularity(morae) {
		return nil
	}
	function, _ := mapEnglishWordFunctionFlags(cfg.Text, morae)
	lengths := englishPhoneLengthsMS(morae, function)
	if cfg.MoraDurationMS > 0 {
		for _, values := range lengths {
			for k := range values {
				values[k] *= cfg.MoraDurationMS / plan.DefaultMoraDurationMS
			}
		}
	}
	return lengths
}

func (englishProfile) PhoneLevelsDB(cfg Config, morae []linguistics.Mora) []float64 {
	function, _ := mapEnglishWordFunctionFlags(cfg.Text, morae)
	return englishPhoneLevelsDB(morae, function)
}

func (englishProfile) AdjustPredictions(cfg Config, model *prosody.Model, morae []linguistics.Mora, predictions []prosody.Prediction, _ []prosody.FeatureFrame) []prosody.Prediction {
	if model != nil || len(morae) == 0 {
		return predictions
	}
	return englishRulePredictions(cfg, morae, predictions)
}

func (englishProfile) DefaultPitchCurve(cfg Config, morae []linguistics.Mora, timings []prosody.MoraTiming, durationMS float64, question bool) (*render.PitchCurve, error) {
	if len(morae) == 0 || len(timings) != len(morae) || durationMS <= 0 {
		return nil, nil
	}
	return englishPitchCurve(cfg, morae, timings, durationMS, question)
}

func (englishProfile) ApplyBoundaryTone(_ Config, curve *render.PitchCurve, _ float64, _ bool) *render.PitchCurve {
	return curve
}

func (englishProfile) TimingTarget(Config) (render.TimingTarget, error) { return nil, nil }

func (englishProfile) PitchDetails(Config, *plan.Plan) []render.PitchDetail { return nil }

var englishFunctionWords = map[string]bool{
	"a": true, "an": true, "the": true,
	"and": true, "or": true, "but": true, "nor": true, "so": true, "yet": true,
	"in": true, "on": true, "at": true, "to": true, "of": true, "for": true,
	"from": true, "by": true, "with": true, "as": true, "into": true, "onto": true,
	"about": true, "over": true, "than": true, "that": true, "this": true,
	"i": true, "me": true, "my": true, "you": true, "your": true,
	"he": true, "him": true, "his": true, "she": true, "her": true,
	"it": true, "its": true, "we": true, "us": true, "our": true,
	"they": true, "them": true, "their": true,
	"am": true, "is": true, "are": true, "was": true, "were": true, "be": true, "been": true,
	"have": true, "has": true, "had": true, "do": true, "does": true, "did": true,
	"will": true, "would": true, "shall": true, "should": true, "can": true, "could": true,
	"may": true, "might": true, "must": true,
}

var englishWhWords = map[string]bool{
	"who": true, "whom": true, "whose": true, "what": true, "which": true,
	"where": true, "when": true, "why": true, "how": true,
}

var englishVoicelessObstruents = map[string]bool{
	"p": true, "t": true, "k": true, "f": true, "th": true, "s": true, "sh": true, "ch": true, "hh": true,
}

var englishVoicedObstruents = map[string]bool{
	"b": true, "d": true, "g": true, "v": true, "dh": true, "z": true, "zh": true, "jh": true,
}

func englishTextWords(text string) []string {
	var words []string
	for _, word := range en.Words(text) {
		if word != "<pause>" {
			words = append(words, strings.ToLower(word))
		}
	}
	return words
}

func englishIsExclamation(text string) bool {
	trimmed := strings.TrimSpace(text)
	return strings.HasSuffix(trimmed, "!") || strings.HasSuffix(trimmed, "！")
}

func mapEnglishWordFunctionFlags(text string, morae []linguistics.Mora) ([]bool, []string) {
	words := englishTextWords(text)
	isFunc := make([]bool, len(morae))
	wordText := make([]string, len(morae))

	wordOrd := -1
	lastWordIdx := -999
	for i, m := range morae {
		if m.Pause {
			lastWordIdx = -999
			continue
		}
		if m.WordIndex != lastWordIdx {
			wordOrd++
			lastWordIdx = m.WordIndex
		}
		if wordOrd >= 0 && wordOrd < len(words) {
			w := words[wordOrd]
			wordText[i] = w
			isFunc[i] = englishFunctionWords[w]
		}
	}
	return isFunc, wordText
}

func isEnglishPhoneGranularity(morae []linguistics.Mora) bool {
	for _, m := range morae {
		if !m.Pause && m.Vowel == "" {
			return true
		}
	}
	return false
}

func isEnglishCodaMora(m linguistics.Mora) bool {
	return len(m.Phones) == 1 && m.Phones[0].Role == "coda"
}

func englishRulePredictions(cfg Config, morae []linguistics.Mora, existing []prosody.Prediction) []prosody.Prediction {
	preds := make([]prosody.Prediction, len(morae))
	copy(preds, existing)
	for i := range preds {
		if preds[i].DurationFactor <= 0 {
			preds[i].DurationFactor = 1
		}
	}
	if cfg.ProsodyPitchOnly {
		return preds
	}

	isFunc, _ := mapEnglishWordFunctionFlags(cfg.Text, morae)
	phoneMode := isEnglishPhoneGranularity(morae)
	var syllables []float64
	if !phoneMode {
		syllables = englishSyllableDurationsMS(morae, englishPhoneLengthsMS(morae, isFunc))
	}

	for i, m := range morae {
		if m.Pause {
			continue
		}
		var dur float64
		if phoneMode {
			dur = englishPhoneDurationMS(morae, i, isFunc[i])
		} else {
			dur = max(60, syllables[i])
		}
		if m.DurationScale > 0 {
			dur /= m.DurationScale
		}
		preds[i].DurationFactor *= dur / plan.DefaultMoraDurationMS
	}
	return preds
}
