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
	values := make([]float64, 0, len(phones))
	for _, sentence := range englishSentences(cfg.Text, morae, phones, starts) {
		values = append(values, make([]float64, sentence.first-len(values))...)
		values = append(values, model.LengthsMS(sentence.Sentence)...)
	}
	values = append(values, make([]float64, len(phones)-len(values))...)
	lengths := make([][]float64, len(morae))
	for i := range morae {
		lengths[i] = values[starts[i]:starts[i+1]]
	}
	return lengths, nil
}

func englishSyllableDurationsMS(morae []linguistics.Mora, lengths [][]float64) []float64 {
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

type englishSentence struct {
	phoneprosody.Sentence
	first int
}

func englishSentences(text string, morae []linguistics.Mora, phones []phoneprosody.Phone, starts []int) []englishSentence {
	var sentences []englishSentence
	add := func(first, end int, question, exclaim bool) {
		for first < end && phones[first].Pause {
			first++
		}
		for first < end && phones[end-1].Pause {
			end--
		}
		if first < end {
			sentences = append(sentences, englishSentence{
				first:    first,
				Sentence: phoneprosody.Sentence{Phones: phones[first:end], Question: question, Exclaim: exclaim},
			})
		}
	}
	first := 0
	for i, m := range morae {
		if m.PauseKind == linguistics.PauseKindPeriod || m.PauseKind == linguistics.PauseKindQuestion {
			add(first, starts[i], m.PauseKind == linguistics.PauseKindQuestion, phones[starts[i]].Mark == "!")
			first = starts[i+1]
		}
	}
	add(first, len(phones), finalPhraseIsQuestion(text), englishIsExclamation(text))
	return sentences
}

func englishPhones(text string, morae []linguistics.Mora) ([]phoneprosody.Phone, []int) {
	function, words := mapEnglishWordFunctionFlags(text, morae)
	var phones []phoneprosody.Phone
	starts := make([]int, len(morae)+1)
	for i, m := range morae {
		starts[i] = len(phones)
		if m.Pause {
			phones = append(phones, phoneprosody.Phone{Pause: true, Mark: englishMark(m.Text)})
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
	mark, word := ".", -1
	for i := len(phones) - 1; i >= 0; i-- {
		switch phone := &phones[i]; {
		case phone.Pause:
			mark, word = phone.Mark, -1
		case word < 0 || phone.Word == word:
			word, phone.Mark = phone.Word, mark
		default:
			word, mark = phone.Word, ""
		}
	}
	return phones, starts
}

func englishMark(text string) string {
	switch text {
	case "、":
		return ","
	case "。":
		return "."
	case "？":
		return "?"
	case "！":
		return "!"
	}
	return text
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
