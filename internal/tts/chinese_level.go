package tts

import (
	"github.com/yh2237/UtauTTS/internal/g2p/zh"
	"github.com/yh2237/UtauTTS/internal/linguistics"
)

var chineseConsonantLevelDB = map[string]float64{
	"b": -0.5, "c": -3.5, "ch": -2.8, "d": -1.5, "f": -12.3, "g": -2.2, "h": -9.0, "j": -2.1, "k": -4.7, "l": -2.1,
	"m": -1.2, "n": -1.3, "p": -3.8, "q": -1.9, "r": -2.2, "s": -9.4, "sh": -6.9, "t": -4.4, "w": -4.6, "x": -7.1,
	"y": -3.7, "z": -3.0, "zh": -2.0,
}

var chineseRhymeLevelDB = map[string]float64{
	"a": 1.2, "e": 0.2, "er": 1.4, "i": -0.7, "n": -1.7, "ng": -1.2, "o": 0.8, "u": -1.6, "v": -0.7,
}

var (
	chineseToneLevelDB  = [6]float64{-0.9, 1.3, -0.5, -1.4, 1.4, -0.9}
	chineseFinalLevelDB = [6]float64{-5.9, -3.9, -3.8, -6.7, -6.4, -5.9}
)

const (
	chineseApicalLevelDB = -1.9
	chineseLevelSlopeDB  = 2.0
)

func (chineseProfile) PhoneLevelsDB(_ Config, morae []linguistics.Mora) []float64 {
	tones := zh.SurfaceTones(morae)
	var levels []float64
	for start := 0; start < len(morae); start++ {
		first := len(levels)
		for ; start < len(morae) && !morae[start].Pause; start++ {
			m := morae[start]
			_, final := chineseInitialFinal(m)
			tone := min(max(0, tones[start]), 5)
			for _, phone := range m.Phones {
				if phone.Role == "onset" {
					levels = append(levels, chineseConsonantLevelDB[phone.Symbol])
					continue
				}
				level := chineseRhymeLevelDB[phone.Symbol]
				if final == "ii" || final == "iii" {
					level = chineseApicalLevelDB
				}
				level += chineseToneLevelDB[tone]
				if start+1 == len(morae) || morae[start+1].Pause {
					level += chineseFinalLevelDB[tone]
				}
				levels = append(levels, level)
			}
		}
		phrase := levels[first:]
		for i := range phrase {
			if len(phrase) > 1 {
				phrase[i] -= chineseLevelSlopeDB * (float64(i)/float64(len(phrase)-1) - 0.5)
			}
		}
	}
	return levels
}
