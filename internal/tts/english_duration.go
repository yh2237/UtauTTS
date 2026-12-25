package tts

import (
	"strings"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/phoneprosody"
)

func englishProsodyModel(cfg Config) (*phoneprosody.Model, error) {
	return phoneprosody.EnglishFromFile(cfg.ProsodyModelPath)
}

func englishPhoneLengthsMS(cfg Config, morae []linguistics.Mora) ([][]float64, error) {
	model, err := englishProsodyModel(cfg)
	if err != nil {
		return nil, err
	}
	phones, starts := englishPhones(cfg.Text, morae)
	return sentenceLengthsMS(model, phoneSentences(cfg.Text, morae, phones, starts), starts), nil
}

func syllableDurationsMS(morae []linguistics.Mora, lengths [][]float64) []float64 {
	durations := make([]float64, len(morae))
	for i, m := range morae {
		for k, p := range m.Phones {
			if p.Role != "onset" {
				durations[i] += lengths[i][k]
			} else if i > 0 {
				durations[i-1] += lengths[i][k]
			}
		}
	}
	return durations
}

func englishPhones(text string, morae []linguistics.Mora) ([]phoneprosody.Phone, []int) {
	function, words := mapEnglishWordFunctionFlags(text, morae)
	var phones []phoneprosody.Phone
	starts := make([]int, len(morae)+1)
	for i, m := range morae {
		starts[i] = len(phones)
		if m.Pause {
			phones = append(phones, phoneprosody.Phone{Pause: true, Mark: phoneMark(m.Text)})
			continue
		}
		for _, p := range m.Phones {
			phone := phoneprosody.Phone{
				Symbol: englishPhoneSymbol(p.Symbol), Role: p.Role, Word: m.WordIndex,
				Function: function[i], Interrogative: englishWhWords[words[i]],
			}
			if p.Role == "nucleus" {
				phone.Stress = m.Stress
			}
			phones = append(phones, phone)
		}
	}
	starts[len(morae)] = len(phones)
	markWords(phones)
	return phones, starts
}

func englishPhoneSymbol(symbol string) string {
	switch symbol = strings.ToLower(symbol); symbol {
	case "ax":
		return "ah"
	case "dx", "q":
		return "t"
	}
	return symbol
}
