package en

import (
	"testing"

	"github.com/yh2237/UtauTTS/internal/g2p"
)

func TestResolveInContextWithLexiconOrder(t *testing.T) {
	for _, tc := range []struct {
		word, symbols string
		source        g2p.Source
		kokoro        bool
	}{
		{"AI", "ˈaɪ", g2p.SourceAcronym, false},
		{"google", "ɡˈuɡᵊl", g2p.SourceMisaki, true},
		{"google", "", g2p.SourceMisaki, false},
	} {
		reading, err := ResolveInContextWithLexicon(tc.word, "", "", func(string) (string, bool) {
			return tc.symbols, tc.symbols != ""
		})
		if err != nil {
			t.Fatal(err)
		}
		if reading.Source != tc.source || (reading.Notation == g2p.NotationKokoro) != tc.kokoro {
			t.Errorf("%s with %q = %+v", tc.word, tc.symbols, reading)
		}
	}
}

func TestEnglishResolve(t *testing.T) {
	for _, tc := range []struct {
		word, phones string
		source       g2p.Source
	}{
		{"ChatGPT", "CH AE1 T JH IY1 P IY2 T IY2", g2p.SourceAcronym},
		{"OpenAI", "OW1 P AH0 N EY1 AY2", g2p.SourceAcronym},
		{"NASA", "N AE1 S AH0", g2p.SourceMisaki},
		{"HELLO", "HH AH0 L OW1", g2p.SourceMisaki},
		{"untended", "AH2 N T EH1 N D IH0 D", g2p.SourceMisaki},
		{"Miku", "M IY1 K UW1", g2p.SourceCompound},
		{"Zundamon", "Z AH0 N D AE1 M AH0 N", g2p.SourceEntity},
		{"DeepSeek", "D IY1 P S IY2 K", g2p.SourceEntity},
		{"Nvidia", "EH0 N V IH1 D IY0 AH0", g2p.SourceMisaki},
		{"phlame", "F L EY M", g2p.SourceRules},
		{"aaa", "AA1", g2p.SourceRules},
	} {
		reading, err := englishResolve(tc.word)
		if err != nil {
			t.Fatalf("%s: %v", tc.word, err)
		}
		if reading.Phones != tc.phones || reading.Source != tc.source {
			t.Errorf("%s = %q (%s), want %q (%s)", tc.word, reading.Phones, reading.Source, tc.phones, tc.source)
		}
	}
}
