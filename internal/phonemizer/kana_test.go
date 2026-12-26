package phonemizer

import (
	"slices"
	"strings"
	"testing"

	"github.com/yh2237/UtauTTS/internal/g2p/en"
	"github.com/yh2237/UtauTTS/internal/g2p/pt"
	"github.com/yh2237/UtauTTS/internal/g2p/zh"
	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

func TestKanaPhonemizer(t *testing.T) {
	english := func(reading string) (linguistics.Utterance, error) {
		return en.Parse(linguistics.PhonemizerEnglishKana, "", reading, nil)
	}
	chinese := func(reading string) (linguistics.Utterance, error) { return zh.Parse("", reading, nil) }
	portuguese := func(reading string) (linguistics.Utterance, error) { return pt.Parse("", reading, nil) }
	for _, tc := range []struct {
		id, reading, missing, want string
		parse                      func(string) (linguistics.Utterance, error)
	}{
		{linguistics.PhonemizerEnglishKana, "S T R AY1 K", "", "す と [わ] い く", english},
		{linguistics.PhonemizerEnglishKana, "HH AH0 L OW1", "", "[は] | [ろ] う", english},
		{linguistics.PhonemizerEnglishKana, "K Y UW1", "", "[きゅ]", english},
		{linguistics.PhonemizerChineseKana, "tian1 xia4", "", "[てぃ] え ん | [しゃ]", chinese},
		{linguistics.PhonemizerChineseKana, "tian1", "てぃ ティ", "と [い] え ん", chinese},
		{linguistics.PhonemizerPortugueseKana, "kˌom.prˈɐ̃.mʊs", "", "[こ] ん | ぷ [ら] ん | [む] す", portuguese},
	} {
		utterance, err := tc.parse(tc.reading)
		if err != nil {
			t.Fatal(err)
		}
		ph, _ := Lookup(tc.id)
		has := func(alias string) bool {
			return !slices.Contains(strings.Fields(tc.missing), alias[strings.LastIndex(alias, " ")+1:])
		}
		hints, err := ph.Aliases(utterance, voicebank.AliasConfig{Has: has})
		if err != nil {
			t.Fatal(err)
		}
		kana := func(names []string) string { return names[0][strings.LastIndex(names[0], " ")+1:] }
		var morae []string
		for _, hint := range hints {
			var units []string
			for _, names := range hint.Onsets {
				units = append(units, kana(names))
			}
			units = append(units, "["+kana(hint.Main)+"]")
			for _, names := range hint.Endings {
				units = append(units, kana(names))
			}
			morae = append(morae, strings.Join(units, " "))
		}
		if got := strings.Join(morae, " | "); got != tc.want {
			t.Errorf("%s %q: got %q, want %q", tc.id, tc.reading, got, tc.want)
		}
	}
}
