package tts

import (
	"math"
	"strings"

	"github.com/yh2237/UtauTTS/internal/g2p/en"
	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/prosody"
	"github.com/yh2237/UtauTTS/internal/render"
)

type englishProfile struct{}

func (englishProfile) Language() string { return linguistics.LanguageEnglish }

func (englishProfile) SupportsStretchAdapt() bool { return false }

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

func (englishProfile) AdjustPredictions(cfg Config, model *prosody.Model, morae []linguistics.Mora, predictions []prosody.Prediction, _ []prosody.FeatureFrame) []prosody.Prediction {
	if model != nil || len(morae) == 0 {
		return predictions
	}
	return englishRulePredictions(cfg, morae, predictions)
}

func (englishProfile) DefaultPitchCurve(cfg Config, morae []linguistics.Mora, timings []prosody.MoraTiming, durationMS float64, question bool) *render.PitchCurve {
	if len(morae) == 0 || len(timings) != len(morae) || durationMS <= 0 {
		return nil
	}
	phrases := buildEnglishProsodicPhrases(cfg.Text, morae, timings, question)
	curve := synthesizeProsodicContour(phrases, durationMS)
	if curve == nil {
		return nil
	}
	return scaleAutomaticPitchCurve(curve, cfg.IntonationStrength)
}

func (englishProfile) ApplyBoundaryTone(_ Config, curve *render.PitchCurve, _ float64, _ bool) *render.PitchCurve {
	// 英語の境界音調はDefaultPitchCurveのフレーズ単位イントネーションに含める。
	return curve
}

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

func englishPrecedingOnsetVoicing(morae []linguistics.Mora, index int, phoneMode bool) int {
	if phoneMode {
		if index <= 0 || morae[index-1].Pause || morae[index-1].Vowel != "" {
			return 0
		}
		sym := strings.ToLower(morae[index-1].Text)
		if englishVoicelessObstruents[sym] {
			return 1
		}
		if englishVoicedObstruents[sym] {
			return -1
		}
		return 0
	}
	var lastOnset string
	for _, p := range morae[index].Phones {
		if p.Role == "onset" {
			lastOnset = strings.ToLower(p.Symbol)
		}
	}
	if englishVoicelessObstruents[lastOnset] {
		return 1
	}
	if englishVoicedObstruents[lastOnset] {
		return -1
	}
	return 0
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

func buildEnglishProsodicPhrases(text string, morae []linguistics.Mora, timings []prosody.MoraTiming, question bool) []prosodicPhrase {
	isFunc, wordText := mapEnglishWordFunctionFlags(text, morae)
	words := englishTextWords(text)
	isWhQuestion := question && len(words) > 0 && englishWhWords[words[0]]
	isExclaim := !question && englishIsExclamation(text)
	phoneMode := isEnglishPhoneGranularity(morae)

	type rawSpan struct {
		startIdx int
		endIdx   int
		isFinal  bool
	}
	var spans []rawSpan
	curStart := -1
	for i, m := range morae {
		if m.Pause {
			if curStart >= 0 {
				spans = append(spans, rawSpan{startIdx: curStart, endIdx: i})
				curStart = -1
			}
			continue
		}
		if curStart < 0 {
			curStart = i
		}
	}
	if curStart >= 0 {
		spans = append(spans, rawSpan{startIdx: curStart, endIdx: len(morae)})
	}
	if len(spans) == 0 {
		return nil
	}
	spans[len(spans)-1].isFinal = true

	phrases := make([]prosodicPhrase, 0, len(spans))
	for _, sp := range spans {
		startMS := timings[sp.startIdx].StartMS
		endMS := timings[sp.endIdx-1].StartMS + timings[sp.endIdx-1].DurationMS
		phDur := math.Max(1.0, endMS-startMS)

		var accentIndices []int
		var microEvents []prosodicMicroEvent
		for i := sp.startIdx; i < sp.endIdx; i++ {
			m := morae[i]
			if m.Pause || m.Vowel == "" {
				continue
			}
			if m.Stress == 1 && (!isFunc[i] || englishWhWords[wordText[i]]) {
				accentIndices = append(accentIndices, i)
			}
			switch englishPrecedingOnsetVoicing(morae, i, phoneMode) {
			case 1:
				microEvents = append(microEvents, prosodicMicroEvent{
					StartMS: timings[i].StartMS, AmpCents: 28.0, DecayMS: 32.0,
				})
			case -1:
				microEvents = append(microEvents, prosodicMicroEvent{
					StartMS: timings[i].StartMS, AmpCents: -16.0, DecayMS: 32.0,
				})
			}
		}
		if len(accentIndices) == 0 {
			for i := sp.endIdx - 1; i >= sp.startIdx; i-- {
				if !morae[i].Pause && morae[i].Vowel != "" {
					accentIndices = append(accentIndices, i)
					break
				}
			}
		}

		accents := make([]prosodicAccent, 0, len(accentIndices))
		nuclearIdx := -1
		if len(accentIndices) > 0 {
			nuclearIdx = accentIndices[len(accentIndices)-1]
		}
		exclaimScale := 1.0
		if isExclaim {
			exclaimScale = 1.15
		}
		resetPos := -1
		if len(accentIndices) >= 5 && phDur > 1800 {
			resetPos = len(accentIndices) / 2
		}
		for k, idx := range accentIndices {
			t := timings[idx]
			center := t.StartMS + t.DurationMS*0.55
			step := k
			if resetPos > 0 && k >= resetPos {
				step = k - resetPos
			}
			amp := 125.0 * math.Pow(0.88, float64(step)) * exclaimScale
			if idx == nuclearIdx {
				if sp.isFinal && question && !isWhQuestion {
					amp = -45.0
				} else {
					amp = math.Max(amp, 105.0*exclaimScale)
				}
			}
			sigma := math.Max(75.0, math.Min(135.0, t.DurationMS*0.85))
			accents = append(accents, prosodicAccent{CenterMS: center, AmpCents: amp, SigmaMS: sigma})
		}

		declStart := 65.0
		if phDur > 1500 {
			declStart = 85.0
		}
		declEnd := -65.0

		boundStart := math.Max(startMS, endMS-260.0)
		if nuclearIdx >= 0 {
			nucMid := timings[nuclearIdx].StartMS + timings[nuclearIdx].DurationMS*0.5
			if endMS-nucMid >= 90.0 && endMS-nucMid <= 420.0 {
				boundStart = nucMid
			}
		}

		var bKind prosodicBoundaryKind
		var bDelta float64
		switch {
		case !sp.isFinal:
			bKind = prosodicBoundaryContinuation
			bDelta = 65.0
		case question && !isWhQuestion:
			bKind = prosodicBoundaryRise
			bDelta = 230.0
		case isExclaim:
			bKind = prosodicBoundaryExclaim
			bDelta = -125.0
		default:
			bKind = prosodicBoundaryFall
			bDelta = -140.0
		}

		phrases = append(phrases, prosodicPhrase{
			StartMS:        startMS,
			EndMS:          endMS,
			DeclStartCents: declStart,
			DeclEndCents:   declEnd,
			Accents:        accents,
			MicroEvents:    microEvents,
			BoundaryKind:   bKind,
			BoundaryStart:  boundStart,
			BoundaryDelta:  bDelta,
		})
	}
	return phrases
}
