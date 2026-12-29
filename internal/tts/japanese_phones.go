package tts

import "github.com/yh2237/UtauTTS/internal/linguistics"

var japaneseConsonantLengthMS = map[string]float64{
	"k": 70, "g": 70, "s": 76, "sh": 76, "z": 70, "j": 72, "t": 65, "ch": 71, "ts": 70, "d": 60, "n": 70, "h": 75, "f": 73,
	"b": 65, "p": 70, "m": 69, "y": 74, "r": 60, "w": 60, "v": 65,
}

const (
	japaneseVowelLengthMS  = 30.0
	japaneseClosureLeadMS  = 45.0
	japaneseNasalLeadMS    = 32.0
	japanesePalatalScale   = 0.6
	japanesePalatalGlideMS = 32.0
	japaneseFinalVowelDB   = -4.1
	japaneseFinalNasalDB   = -5.9
	japaneseLevelSlopeDB   = 1.5
	japaneseMoraicNasalDB  = -0.2
)

var japanesePhoneLevelDB = map[string]float64{
	"a": -0.3, "i": -1.9, "u": -1.3, "e": 0.9, "o": 0.6,
	"k": -7.7, "g": -3, "s": -6.4, "sh": -6.8, "z": -7.7, "j": -3.8, "t": -6.3, "ch": -6.3, "ts": -5.2, "d": -3, "n": -0.6, "h": -12.9, "f": -13.8,
	"b": -3, "p": -4.8, "m": -1.2, "y": -0.9, "r": -5.5, "w": -3.6, "v": -3.5,
}

func (japaneseProfile) PhoneLengthsMS(_ Config, morae []linguistics.Mora) ([][]float64, error) {
	lengths := make([][]float64, len(morae))
	for i, mora := range morae {
		lengths[i] = make([]float64, max(1, len(mora.Phones)))
		palatal := len(mora.Phones) == 3
		for k, phone := range mora.Phones {
			length := japaneseVowelLengthMS
			switch {
			case mora.Vowel == "n" && phone.Role == "onset":
				length = japaneseNasalLeadMS
			case mora.Vowel == "cl" && phone.Role == "onset":
				length = japaneseClosureLeadMS
			case palatal && k == 0:
				length = japaneseConsonantLengthMS[phone.Symbol] * japanesePalatalScale
			case palatal && k == 1:
				length = japanesePalatalGlideMS
			case phone.Role == "onset":
				length = japaneseConsonantLengthMS[phone.Symbol]
			}
			lengths[i][k] = length
		}
	}
	return lengths, nil
}

func (japaneseProfile) PhoneLevelsDB(_ Config, morae []linguistics.Mora) []float64 {
	var levels []float64
	for start := 0; start < len(morae); start++ {
		first, last := len(levels), -1
		for ; start < len(morae) && !morae[start].Pause; start++ {
			mora := morae[start]
			for _, phone := range mora.Phones {
				level := japanesePhoneLevelDB[phone.Symbol]
				switch {
				case mora.Vowel == "cl":
					level = 0
				case mora.Vowel == "n":
					level = japaneseMoraicNasalDB
				case phone.Role == "nucleus":
					last = len(levels)
				}
				levels = append(levels, level)
			}
		}
		phrase := levels[first:]
		for i := range phrase {
			switch {
			case phrase[i] == 0:
				continue
			case first+i == last:
				phrase[i] += japaneseFinalVowelDB
			case first+i > last:
				phrase[i] += japaneseFinalNasalDB
			}
			if len(phrase) > 1 {
				phrase[i] -= japaneseLevelSlopeDB * (float64(i)/float64(len(phrase)-1) - 0.5)
			}
		}
	}
	return levels
}
