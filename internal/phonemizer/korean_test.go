package phonemizer

import (
	"slices"
	"strings"
	"testing"

	"github.com/yh2237/UtauTTS/internal/g2p/ko"
	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

func TestKoreanPhonemizer(t *testing.T) {
	const (
		cvvc = "- ga,ga,gga,kka,ka,a g,a k,a n,n g,a,a a,ha,a h,wa,a w,eui,si,ssa,a s,a ss,a ng,ng a,ga,la,ra,a l,a r,a R,ng R"
		cvc  = "ga,gga,ka,ak,an,a,ha,ang,la,ra,al"
		vcv  = "- ga,a ga,- gga,a gga,a n,n ga,a a,ng a,a k,a ng"
	)
	for _, tc := range []struct{ name, aliases, reading, want string }{
		{"CVVC", cvvc, "가가", "- ga | a g ga a R"},
		{"coda", cvvc, "간가", "- ga a n | n g ga a R"},
		{"stop coda", cvvc, "각까", "- ga a k | gga a R"},
		{"velar nasal before vowel", cvvc, "강아", "- ga a ng | ng a a R"},
		{"glide", cvvc, "가와", "- ga | a w wa a R"},
		{"liquids", cvvc, "갈라 가라", "- ga a l | la | a g ga | a r ra a R"},
		{"CVC", cvc, "간각까", "ga an | ga ak | gga"},
		{"VCV", vcv, "가간가", "- ga | a ga a n | n ga"},
		{"VCV after a stop", vcv, "각까", "- ga a k | - gga"},
	} {
		utterance, err := ko.Parse("", tc.reading, nil)
		if err != nil {
			t.Fatal(err)
		}
		aliases := strings.Split(tc.aliases, ",")
		has := func(alias string) bool { return slices.Contains(aliases, alias) }
		ph, _ := Lookup(linguistics.PhonemizerKorean)
		hints, err := ph.Aliases(utterance, voicebank.AliasConfig{Has: has})
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		var syllables []string
		for _, hint := range hints {
			var units []string
			for _, names := range slices.Concat(hint.Onsets, [][]string{hint.Main}, hint.Endings) {
				if i := slices.IndexFunc(names, has); i >= 0 {
					units = append(units, names[i])
				}
			}
			syllables = append(syllables, strings.Join(units, " "))
		}
		if got := strings.Join(syllables, " | "); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}
