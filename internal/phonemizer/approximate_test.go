package phonemizer

import (
	"context"
	"strings"
	"testing"

	"github.com/yh2237/UtauTTS/internal/g2p"
	"github.com/yh2237/UtauTTS/internal/g2p/en"
	"github.com/yh2237/UtauTTS/internal/g2p/es"
	_ "github.com/yh2237/UtauTTS/internal/g2p/ja"
	"github.com/yh2237/UtauTTS/internal/g2p/zh"
	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

func TestApproximatePhonemizer(t *testing.T) {
	english := func(reading string) (linguistics.Utterance, error) {
		return en.Parse(linguistics.PhonemizerEnglishApproximate, "", reading, nil)
	}
	chinese := func(reading string) (linguistics.Utterance, error) { return zh.Parse("", reading, nil) }
	spanish := func(text string) (linguistics.Utterance, error) { return es.Parse(text, "", nil) }
	japanese := func(reading string) (linguistics.Utterance, error) {
		return g2p.Analyze(context.Background(), linguistics.LanguageJapanese, g2p.Input{Reading: reading, Phonemizer: linguistics.PhonemizerJapaneseApproximate})
	}
	const (
		kana              = "あ,い,う,え,お,か,く,さ,す,た,て,てぃ,と,ど,ほ,は,ふ,ら,ろ,ん,きゅ,わ,しゃ,a い,a ん,o う,e ん"
		arpabet           = "- hh,hh ah,ah l,l ow,ow -,- s,s t,t r,r ay,ay k,k -"
		pinyin            = "- ni,ni,hao,i h,ka,ma,na,lo,a m,a l,o R"
		japaneseOnSpanish = "- ki,ki,to,i t,sa,ma,a m,su,a s,s -,o -"
	)
	for _, tc := range []struct {
		name, id, suggested, aliases, reading, want string
		parse                                       func(string) (linguistics.Utterance, error)
	}{
		{"cluster on kana", linguistics.PhonemizerEnglishApproximate, linguistics.PhonemizerJapanese, kana, "S T R AY1 K", "す と [わ] a い く", english},
		{"palatal on kana", linguistics.PhonemizerEnglishApproximate, linguistics.PhonemizerJapanese, kana, "K Y UW1", "[きゅ]", english},
		{"Chinese on kana", linguistics.PhonemizerChineseApproximate, linguistics.PhonemizerJapanese, kana, "tian1 xia4", "[てぃ] え e ん | [しゃ]", chinese},
		{"recorded transitions", linguistics.PhonemizerEnglishApproximate, linguistics.PhonemizerEnglish, arpabet, "HH AH0 L OW1", "- hh [hh ah] | ah l [l ow] ow -", english},
		{"English r beside l", linguistics.PhonemizerEnglishApproximate, linguistics.PhonemizerSpanish, "ra,la,wa,a l,a r,ka", "R AA1 L", "[ra] a l", english},
		{"Spanish on pinyin", linguistics.PhonemizerSpanishApproximate, linguistics.PhonemizerChinese, pinyin, "malo", "[ma] | a l [lo] o R", spanish},
		{"Japanese geminate and long vowel", linguistics.PhonemizerJapaneseApproximate, linguistics.PhonemizerSpanish, japaneseOnSpanish, "キットー", "[- ki] | [i t] | [to] | [o -]", japanese},
		{"Japanese moraic nasal", linguistics.PhonemizerJapaneseApproximate, linguistics.PhonemizerSpanish, japaneseOnSpanish, "サンマ", "[sa] | [a m] | [ma]", japanese},
		{"Japanese devoiced ending", linguistics.PhonemizerJapaneseApproximate, linguistics.PhonemizerSpanish, japaneseOnSpanish, "マス", "[ma] | [a s] s -", japanese},
	} {
		utterance, err := tc.parse(tc.reading)
		if err != nil {
			t.Fatal(err)
		}
		ph, _ := Lookup(tc.id)
		hints, err := ph.Aliases(utterance, voicebank.AliasConfig{Inventory: func() (string, []string, []string) { return tc.suggested, strings.Split(tc.aliases, ","), nil }})
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		var morae []string
		for _, hint := range hints {
			var units []string
			for _, names := range hint.Onsets {
				units = append(units, names[0])
			}
			units = append(units, "["+strings.Join(hint.Main, " / ")+"]")
			for _, names := range hint.Endings {
				units = append(units, names[0])
			}
			morae = append(morae, strings.Join(units, " "))
		}
		if got := strings.Join(morae, " | "); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}
