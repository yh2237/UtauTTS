package tts

import (
	"math"

	"github.com/yh2237/UtauTTS/internal/phoneprosody"
	"github.com/yh2237/UtauTTS/internal/prosody"
)

type phoneSentence struct {
	phoneprosody.Sentence
	first int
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
