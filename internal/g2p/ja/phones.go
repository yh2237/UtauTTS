package ja

import (
	"strings"

	"github.com/yh2237/UtauTTS/internal/linguistics"
)

const (
	closure      = "cl"
	moraicNasal  = "n"
	palatalGlide = "y"
)

func addPhones(morae []linguistics.Mora) {
	for i := range morae {
		mora := &morae[i]
		if mora.Pause {
			continue
		}
		mora.Language = linguistics.LanguageJapanese
		mora.Phones = nil
		add := func(symbol, role string) {
			mora.Phones = append(mora.Phones, linguistics.Phone{Symbol: symbol, Role: role})
		}
		switch {
		case mora.Text == "ー" && (mora.Vowel == moraicNasal || mora.Vowel == closure):
			add(mora.Vowel, "coda")
		case mora.Vowel == moraicNasal:
			add(moraicNasal, "onset")
			add(moraicNasal, "coda")
		case mora.Vowel == closure:
			symbol := closure
			if i+1 < len(morae) && !morae[i+1].Pause {
				if next := onsetSymbols(morae[i+1]); len(next) > 0 {
					symbol = next[0]
				}
			}
			add(symbol, "onset")
			add(symbol, "coda")
		case mora.Vowel != "":
			for _, symbol := range onsetSymbols(*mora) {
				add(symbol, "onset")
			}
			add(mora.Vowel, "nucleus")
		}
	}
}

func onsetSymbols(mora linguistics.Mora) []string {
	kana := []rune(mora.Text)
	if mora.Vowel == moraicNasal || mora.Vowel == closure || mora.Text == "を" || len(kana) == 0 {
		return nil
	}
	if consonant := mora.Consonant; consonant != "" {
		if base, ok := strings.CutSuffix(consonant, palatalGlide); ok && base != "" {
			return []string{base, palatalGlide}
		}
		return []string{consonant}
	}
	if len(kana) == 1 {
		return nil
	}
	base, small := linguistics.ConsonantOf(string(kana[0])), kana[1]
	switch kana[0] {
	case 'う':
		return []string{"w"}
	case 'い':
		return []string{palatalGlide}
	case 'し', 'ち', 'じ', 'ぢ', 'ふ', 'つ':
		if strings.ContainsRune("ゃゅょ", small) {
			return []string{base, palatalGlide}
		}
		return []string{base}
	case 'く', 'ぐ':
		return []string{base, "w"}
	}
	switch {
	case base == "":
		return nil
	case strings.ContainsRune("ゃゅょ", small), strings.ContainsRune("きぎにひびぴみり", kana[0]):
		return []string{base, palatalGlide}
	}
	return []string{base}
}
