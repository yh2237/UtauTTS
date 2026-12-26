package zh

import (
	"strings"

	"github.com/yh2237/UtauTTS/internal/linguistics"
)

// SurfaceTonesは語彙上の声調を残したまま連続変調後の声調列を求める。
func SurfaceTones(morae []linguistics.Mora) []int {
	tones := make([]int, len(morae))
	for i, m := range morae {
		tones[i] = m.Tone
	}
	for i, m := range morae {
		if m.Pause || i+1 == len(morae) || morae[i+1].Pause {
			continue
		}
		next := morae[i+1].Tone
		if m.SourceText == "不" && m.Tone == 4 && next == 4 {
			tones[i] = 2
		}
		if m.SourceText == "一" && m.Tone == 1 && !ordinalOrNumeral(morae, i) {
			if next == 4 {
				tones[i] = 2
			} else if next >= 1 && next <= 3 {
				tones[i] = 4
			}
		}
	}
	for i := 0; i+1 < len(morae); i++ {
		if !morae[i].Pause && !morae[i+1].Pause && !morae[i].WordEnd && morae[i].WordIndex == morae[i+1].WordIndex && tones[i] == 3 && tones[i+1] == 3 {
			tones[i] = 2
		}
	}
	for i := len(morae) - 2; i >= 0; i-- {
		if !morae[i].Pause && !morae[i+1].Pause && tones[i] == 3 && tones[i+1] == 3 {
			tones[i] = 2
		}
	}
	return tones
}

const chineseNumerals = "零一二三四五六七八九十百千万亿点"

func ordinalOrNumeral(morae []linguistics.Mora, i int) bool {
	isNumeral := func(j int) bool {
		return morae[j].SourceText != "" && strings.Contains(chineseNumerals, morae[j].SourceText)
	}
	if morae[i+1].SourceText != "" && strings.Contains("零一二三四五六七八九十", morae[i+1].SourceText) {
		return true
	}
	if i == 0 || morae[i-1].Pause {
		return false
	}
	return morae[i-1].SourceText == "第" || isNumeral(i-1) || morae[i].WordEnd && morae[i-1].WordIndex == morae[i].WordIndex
}
