package tts

import (
	"strings"

	"github.com/yh2237/UtauTTS/internal/linguistics"
)

var englishPhoneMS = map[string]float64{
	"aa": 80.0, "ae": 81.8, "ah": 62.7, "ao": 80.1, "aw": 115.6, "ay": 111.8, "b": 64.0, "ch": 125.3,
	"d": 65.6, "dh": 58.7, "eh": 62.8, "er": 98.0, "ey": 98.5, "f": 99.1, "g": 71.0, "hh": 78.0,
	"ih": 64.6, "iy": 89.6, "jh": 99.1, "k": 90.2, "l": 75.4, "m": 72.3, "n": 63.9, "ng": 80.2, "ow": 97.8,
	"oy": 127.4, "p": 88.8, "r": 72.8, "s": 111.4, "sh": 137.6, "t": 73.0, "th": 95.7, "uh": 55.7,
	"uw": 68.5, "v": 75.1, "w": 68.1, "y": 76.6, "z": 93.8, "zh": 101.3,
}

func splitEnglishPhones(morae []linguistics.Mora) ([]linguistics.Mora, []int) {
	var phones []linguistics.Mora
	starts := make([]int, len(morae))
	for i, m := range morae {
		starts[i] = len(phones)
		if m.Pause || len(m.Phones) < 2 {
			phones = append(phones, m)
			continue
		}
		for _, p := range m.Phones {
			part := m
			part.Text, part.Consonant, part.Vowel, part.Phones = p.Symbol, "", "", []linguistics.Phone{p}
			if p.Role == "nucleus" {
				part.Vowel = p.Symbol
			} else {
				part.Consonant, part.Stress = p.Symbol, 0
			}
			phones = append(phones, part)
		}
	}
	return phones, starts
}

func englishPhoneLengthsMS(morae []linguistics.Mora, function []bool) [][]float64 {
	phones, starts := splitEnglishPhones(morae)
	lengths := make([][]float64, len(morae))
	for i, m := range morae {
		for k := range m.Phones {
			lengths[i] = append(lengths[i], englishPhoneDurationMS(phones, starts[i]+k, function[i]))
		}
	}
	return lengths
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

func englishPhoneSymbol(symbol string) string {
	switch symbol = strings.ToLower(symbol); symbol {
	case "ax":
		return "ah"
	case "dx", "q":
		return "t"
	}
	return symbol
}

func englishPhoneDurationMS(morae []linguistics.Mora, i int, function bool) float64 {
	speech := func(j int) bool { return j >= 0 && j < len(morae) && !morae[j].Pause }
	consonant := func(j int) bool { return speech(j) && morae[j].Vowel == "" }
	sameWord := func(j int) bool { return speech(j) && morae[j].WordIndex == morae[i].WordIndex }
	m := morae[i]
	coda := isEnglishCodaMora(m)
	next := i + 1
	for consonant(next) {
		next++
	}
	final := !speech(next) && (m.Vowel != "" || coda)

	ms := englishPhoneMS[englishPhoneSymbol(m.Text)]
	if ms == 0 {
		ms = 80
	}
	if m.Vowel != "" {
		switch {
		case m.Stress == 1 && function:
			ms *= 0.981
		case m.Stress == 1:
			ms *= 1.236
		case m.Stress == 2:
			ms *= 1.080
		default:
			ms *= 0.852
		}
		switch {
		case sameWord(i+1) && isEnglishCodaMora(morae[i+1]):
			switch coda := strings.ToLower(morae[i+1].Text); {
			case englishVoicelessObstruents[coda]:
				ms *= 1.059
			case englishVoicedObstruents[coda]:
				ms *= 1.093
			default:
				ms *= 0.968
			}
		case !sameWord(i+1) && !final:
			ms *= 1.024
		}
		if final {
			ms *= 1.655
		}
		return ms
	}
	if coda {
		ms *= 0.972
	} else {
		ms *= 0.922
		if speech(next) && morae[next].Stress == 1 && !function {
			ms *= 1.185
		}
	}
	if consonant(i - 1) {
		ms *= 0.827
	}
	if !sameWord(i - 1) {
		ms *= 1.218
	}
	if function {
		ms *= 0.877
	}
	switch {
	case final && !speech(i+1):
		ms *= 1.805
	case final:
		ms *= 1.352
	}
	return ms
}
