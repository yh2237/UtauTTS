package tts

import "github.com/yh2237/UtauTTS/internal/linguistics"

var englishPhoneLevelDB = map[string]float64{
	"aa": 0.2, "ae": -1.4, "ah": -0.9, "ao": -0.9, "aw": 0.1, "ay": -0.2, "b": -1.6, "ch": -3.5,
	"d": -2.2, "dh": -13.6, "eh": -0.1, "er": -0.4, "ey": -0.2, "f": -20.0, "g": -2.3, "hh": -10.6,
	"ih": -0.6, "iy": -0.7, "jh": -1.7, "k": -7.2, "l": -0.8, "m": -1.3, "n": -1.6, "ng": -1.8, "ow": 0.3,
	"oy": 0.0, "p": -4.5, "r": -0.2, "s": -7.3, "sh": -6.6, "t": -5.4, "th": -19.5, "uh": 0.6,
	"uw": -1.2, "v": -11.8, "w": -5.4, "y": -2.4, "z": -8.2, "zh": -4.6,
}

var englishPhoneLoudness = map[string]float64{
	"ch": 0.68, "f": 0.32, "hh": 0.48, "jh": 0.61, "k": 0.46, "p": 0.34, "s": 0.50, "sh": 0.66, "t": 0.48, "th": 0.32, "z": 0.46, "zh": 0.56,
}

func englishPhoneLevelsDB(morae []linguistics.Mora, function []bool) []float64 {
	var levels []float64
	for start := 0; start < len(morae); start++ {
		if morae[start].Pause {
			continue
		}
		first, lastVowel := len(levels), -1
		for ; start < len(morae) && !morae[start].Pause; start++ {
			m := morae[start]
			for _, phone := range m.Phones {
				level := englishPhoneLevelDB[englishPhoneSymbol(phone.Symbol)]
				if phone.Role == "nucleus" {
					lastVowel = len(levels)
					if m.Stress == 1 && !function[start] {
						level += 2.6
					}
				}
				levels = append(levels, level)
			}
		}
		phrase := levels[first:]
		for i := range phrase {
			switch {
			case first+i == lastVowel:
				phrase[i] -= 3.2
			case first+i > lastVowel:
				phrase[i] -= 4.9
			}
			if len(phrase) > 1 {
				phrase[i] -= 2.7 * (float64(i)/float64(len(phrase)-1) - 0.5)
			}
		}
	}
	return levels
}
