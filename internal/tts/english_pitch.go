package tts

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/prosody"
	"github.com/yh2237/UtauTTS/internal/render"
	"github.com/yh2237/UtauTTS/internal/settings"
	"github.com/yh2237/UtauTTS/internal/speechtiming"
)

const (
	englishPitchOffsetCents         = 220
	englishSyllablePitchSmoothingMS = 40
)

type englishPhone struct {
	mora           linguistics.Mora
	function       bool
	word           string
	startMS, endMS float64
}

func englishPitchCurve(cfg Config, morae []linguistics.Mora, timings []prosody.MoraTiming, durationMS float64, question bool) (*render.PitchCurve, error) {
	if cfg.NoDefaultPitch || cfg.IntonationStrength <= 0 {
		return nil, nil
	}
	if cfg.ProsodyModel != nil && !cfg.ProsodyModel.SupportsLanguage(linguistics.LanguageEnglish) {
		language := cfg.ProsodyModel.Language
		if language == "" {
			language = linguistics.LanguageJapanese
		}
		return nil, fmt.Errorf("prosody model %q supports language %q, not %q", cfg.ProsodyModel.ID, language, linguistics.LanguageEnglish)
	}
	path := cfg.ProsodyModelPath
	if path != "" && !strings.EqualFold(filepath.Ext(path), ".safetensors") {
		return nil, fmt.Errorf("prosody model %q is not an English prosody model", path)
	}
	model, err := speechtiming.DefaultEnglishProsodyFromFile(path)
	if err != nil {
		return nil, err
	}
	cents := make([]float64, int(math.Ceil(durationMS/10))+1)
	written := make([]bool, len(cents))
	phones := englishPhones(cfg, morae, timings)
	for start := 0; start < len(phones); {
		end := start
		for end < len(phones) && !englishSentenceEnd(phones[end].mora) {
			end++
		}
		sentence := speechtiming.EnglishSentence{Question: question, Exclaim: englishIsExclamation(cfg.Text)}
		if end < len(phones) {
			pause := phones[end].mora
			sentence.Question = pause.PauseKind == linguistics.PauseKindQuestion
			sentence.Exclaim = pause.Text == "!" || pause.Text == "！"
		}
		for start < end && phones[start].mora.Pause {
			start++
		}
		if start < end {
			offset := phones[start].startMS
			sentence.Tokens = englishTokens(phones[start:end], offset)
			first := int(math.Round(offset / 10))
			values := model.Cents(sentence)
			if !isEnglishPhoneGranularity(morae) {
				speech := make([]bool, len(values))
				for _, token := range sentence.Tokens {
					for t := max(0, int(math.Round(token.StartMS/10))); !token.Pause && t < min(len(values), int(math.Round(token.EndMS/10))); t++ {
						speech[t] = true
					}
				}
				values = prosody.SmoothPitchPhrases(values, speech, 10, englishSyllablePitchSmoothingMS)
			}
			for t, value := range values {
				if index := first + t; index >= 0 && index < len(cents) {
					cents[index], written[index] = value, true
				}
			}
		}
		start = end + 1
	}
	last := -1
	for t := range cents {
		if written[t] {
			if last < 0 {
				for i := range t {
					cents[i] = cents[t]
				}
			}
			last = t
		} else if last >= 0 {
			cents[t] = cents[last]
		}
	}
	if last < 0 {
		return nil, nil
	}
	factor := cfg.IntonationStrength / settings.Number("intonation_strength")
	for t := range cents {
		cents[t] = cents[t]*factor + englishPitchOffsetCents*min(1, factor)
	}
	return &render.PitchCurve{FrameMS: 10, Cents: cents}, nil
}

func englishSentenceEnd(m linguistics.Mora) bool {
	return m.Pause && (m.PauseKind == linguistics.PauseKindPeriod || m.PauseKind == linguistics.PauseKindQuestion)
}

func englishTokens(phones []englishPhone, offset float64) []speechtiming.EnglishToken {
	tokens := make([]speechtiming.EnglishToken, len(phones))
	for i, p := range phones {
		token := speechtiming.EnglishToken{Pause: p.mora.Pause, StartMS: p.startMS - offset, EndMS: p.endMS - offset}
		if !p.mora.Pause {
			token.Phone, token.Stress = englishPhoneSymbol(p.mora.Text), p.mora.Stress
			token.Word, token.WordText = p.mora.WordIndex, p.word
			token.Function, token.Question = p.function, englishWhWords[p.word]
			if len(p.mora.Phones) > 0 {
				token.Role = p.mora.Phones[0].Role
			}
		}
		tokens[i] = token
	}
	return tokens
}

func englishPhones(cfg Config, morae []linguistics.Mora, timings []prosody.MoraTiming) []englishPhone {
	function, words := mapEnglishWordFunctionFlags(cfg.Text, morae)
	expanded, starts := splitEnglishPhones(morae)
	phones := make([]englishPhone, len(expanded))
	for i := range morae {
		end := len(expanded)
		if i+1 < len(morae) {
			end = starts[i+1]
		}
		for j := starts[i]; j < end; j++ {
			phones[j] = englishPhone{mora: expanded[j], function: function[i], word: words[i], startMS: timings[i].StartMS, endMS: timings[i].StartMS + timings[i].DurationMS}
		}
	}
	lengths := englishProfile{}.PhoneLengthsMS(cfg, morae)
	if lengths == nil {
		return phones
	}
	j := 0
	for _, timing := range plan.VowelAlignedPhones(morae, lengths, timings) {
		for phones[j].mora.Pause {
			j++
		}
		phones[j].startMS, phones[j].endMS = timing.StartMS, timing.StartMS+timing.DurationMS
		j++
	}
	for j := range phones[:len(phones)-1] {
		if phones[j].mora.Pause {
			phones[j].endMS = phones[j+1].startMS
		}
	}
	return phones
}
