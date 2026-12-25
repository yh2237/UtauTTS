package tts

import (
	"math"
	"strings"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/phoneprosody"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/prosody"
)

type phoneSentence struct {
	phoneprosody.Sentence
	first int
}

func phoneSentences(text string, morae []linguistics.Mora, phones []phoneprosody.Phone, starts []int) []phoneSentence {
	var sentences []phoneSentence
	add := func(first, end int, question, exclaim bool) {
		for first < end && phones[first].Pause {
			first++
		}
		for first < end && phones[end-1].Pause {
			end--
		}
		if first < end {
			sentences = append(sentences, phoneSentence{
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
	add(first, len(phones), finalPhraseIsQuestion(text), isExclamation(text))
	return sentences
}

func isExclamation(text string) bool {
	trimmed := strings.TrimSpace(text)
	return strings.HasSuffix(trimmed, "!") || strings.HasSuffix(trimmed, "！")
}

func markWords(phones []phoneprosody.Phone) {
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
}

func phoneMark(text string) string {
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

func placePhones(phones []phoneprosody.Phone, starts []int, morae []linguistics.Mora, lengths [][]float64, timings []prosody.MoraTiming) {
	spreadPhones(phones, starts, timings)
	j := 0
	for _, timing := range plan.VowelAlignedPhones(morae, lengths, timings) {
		for phones[j].Pause {
			j++
		}
		phones[j].StartMS, phones[j].EndMS = timing.StartMS, timing.StartMS+timing.DurationMS
		j++
	}
	for j := range phones[:len(phones)-1] {
		if phones[j].Pause {
			phones[j].EndMS = phones[j+1].StartMS
		}
	}
}

func spreadPhones(phones []phoneprosody.Phone, starts []int, timings []prosody.MoraTiming) {
	for i, timing := range timings {
		for j := starts[i]; j < starts[i+1]; j++ {
			phones[j].StartMS, phones[j].EndMS = timing.StartMS, timing.StartMS+timing.DurationMS
		}
	}
}

func sentenceLengthsMS(model *phoneprosody.Model, sentences []phoneSentence, starts []int) [][]float64 {
	count := starts[len(starts)-1]
	values := make([]float64, 0, count)
	for _, sentence := range sentences {
		values = append(values, make([]float64, sentence.first-len(values))...)
		values = append(values, model.LengthsMS(sentence.Sentence)...)
	}
	values = append(values, make([]float64, count-len(values))...)
	lengths := make([][]float64, len(starts)-1)
	for i := range lengths {
		lengths[i] = values[starts[i]:starts[i+1]]
	}
	return lengths
}

func sentencePitchCents(model *phoneprosody.Model, sentences []phoneSentence, durationMS, smoothingMS float64) []float64 {
	cents := make([]float64, int(math.Ceil(durationMS/phoneprosody.FrameMS))+1)
	written := make([]bool, len(cents))
	for _, sentence := range sentences {
		offset := sentence.Phones[0].StartMS
		for i := range sentence.Phones {
			sentence.Phones[i].StartMS -= offset
			sentence.Phones[i].EndMS -= offset
		}
		values := model.Cents(sentence.Sentence)
		if smoothingMS > 0 {
			speech := make([]bool, len(values))
			for _, phone := range sentence.Phones {
				first, end := int(math.Round(phone.StartMS/phoneprosody.FrameMS)), int(math.Round(phone.EndMS/phoneprosody.FrameMS))
				for t := max(0, first); !phone.Pause && t < min(len(values), end); t++ {
					speech[t] = true
				}
			}
			values = prosody.SmoothPitchPhrases(values, speech, phoneprosody.FrameMS, smoothingMS)
		}
		first := int(math.Round(offset / phoneprosody.FrameMS))
		for t, value := range values {
			if index := first + t; index >= 0 && index < len(cents) {
				cents[index], written[index] = value, true
			}
		}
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
		return nil
	}
	return cents
}
