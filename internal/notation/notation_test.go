package notation

import (
	"fmt"
	"strings"
	"testing"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/phonetics"
)

func TestParse(t *testing.T) {
	for _, tc := range []struct{ phonemizer, alias, want string }{
		{linguistics.PhonemizerJapanese, "- か", "^k a 0/1"},
		{linguistics.PhonemizerJapanese, "a カ", "a k a 1/2"},
		{linguistics.PhonemizerJapanese, "a k", "a k 1/1"},
		{linguistics.PhonemizerJapanese, "a R", "a$ 1/1"},
		{linguistics.PhonemizerJapanese, "n", "ɴ 0/0"},
		{linguistics.PhonemizerJapanese, "kan", ""},
		{linguistics.PhonemizerEnglish, "s t", "s t 1/1"},
		{linguistics.PhonemizerEnglish, "sample", ""},
		{linguistics.PhonemizerEnglishDelta, "- streI", "^s t ɹ e ɪ̯ 0/3"},
		{linguistics.PhonemizerEnglishDelta, "A k-", "ɑ k$ 1/1"},
		{linguistics.PhonemizerEnglishVCCV, "ang", "ɑ ŋ 1/1"},
		{linguistics.PhonemizerSpanish, "que", "k e̞ 0/1"},
		{linguistics.PhonemizerPortuguese, "k6~", "k ɐ̃ 0/1"},
		{linguistics.PhonemizerKorean, "- ggyeo", "^k͈ j ʌ 0/2"},
		{linguistics.PhonemizerKorean, "eo ng", "ʌ ŋ 1/1"},
	} {
		units := notations[tc.phonemizer].Parse(tc.alias)
		got := ""
		if len(units) > 0 {
			got = strings.Join(units[0].Sounds, " ")
			if units[0].Start {
				got = "^" + got
			}
			if units[0].End {
				got += "$"
			}
			got += fmt.Sprintf(" %d/%d", units[0].Context, units[0].Boundary)
		}
		if got != tc.want {
			t.Errorf("%s %q: got %q, want %q", tc.phonemizer, tc.alias, got, tc.want)
		}
	}
}

func TestNotationsUseKnownSounds(t *testing.T) {
	for _, notation := range []*Notation{kana, arpabet, xsampa, vccv, pinyin, spanish, portuguese, korean, italian, cyrillic} {
		for symbol, readings := range notation.symbols {
			if len(symbol) > longestSymbol {
				t.Errorf("symbol %q is longer than %d bytes", symbol, longestSymbol)
			}
			for _, reading := range readings {
				for _, sound := range reading.sounds {
					if !phonetics.Known(sound) {
						t.Errorf("symbol %q uses unknown sound %q", symbol, sound)
					}
				}
			}
		}
	}
}

func TestDetect(t *testing.T) {
	for _, tc := range []struct {
		aliases string
		want    *Notation
	}{
		{"あ,か,a か,a k,n R", kana},
		{"3,p3,5,t5,3 p,a -,gna", italian},
		{"а_бь,ба,бя,э,э-", cyrillic},
		{"а,б,ка2,ka", cyrillic},
	} {
		if got := Detect(linguistics.PhonemizerJapanese, strings.Split(tc.aliases, ",")); got != tc.want {
			t.Errorf("wrong notation for %q", tc.aliases)
		}
	}
}
