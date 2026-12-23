package pt

import (
	"strings"
	"testing"

	"github.com/yh2237/UtauTTS/internal/linguistics"
)

// 期待値はmisakiのEspeakG2P（espeak-ng pt-br）の出力に、音節の区切りを足したもの。
func TestPortugueseReadingMatchesKokoroPhonemes(t *testing.T) {
	cases := map[string]string{
		"obrigado":                        "ˌo.bri.ɡˈa.dʊ",
		"cidade":                          "sˌi.dˈa.ʤy",
		"pão":                             "pˈɐ̃ʊ̃",
		"gente":                           "ʒˈAŋ.ʧy",
		"Brasil":                          "bra.zˈiʊ",
		"tarde":                           "tˈaɾə.ʤy",
		"carro":                           "kˈa.xʊ",
		"exame":                           "ˌe.zˈɐ̃.my",
		"infância":                        "ˌiŋ.fˈɐ̃ŋ.sjæ",
		"arco-íris":                       "ˈaɾə.kʊ.ˈi.ɾis",
		"Você quer tomar um café comigo?": "vo.sˌe kˈɛr to.mˈaɾ ũŋ ka.fˈɛ kˌo.mˈi.ɡʊ ?",
		"O avião sai às oito horas.":      "u ˌa.vi.ˈɐ̃ʊ̃ sˈI aːz ˈoɪ.tw ˈɔ.ɾæs .",
	}
	for text, want := range cases {
		got, err := PortugueseReading(text, nil)
		if err != nil {
			t.Fatalf("%q: %v", text, err)
		}
		if got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}

func TestPortugueseNumbersAndCurrency(t *testing.T) {
	cases := map[string][]string{
		"O preço é R$ 3,50.":  {"trˈes xe.ˈIz", "sˌiŋ.kˈAŋ.tæ"},
		"Custa R$ 1.000,00.":  {"mˈiʊ xe.ˈIs"},
		"O preço é US$ 3,50.": {"trˈez dˈɔ.læ.ɾyz", "sˌiŋ.kˈAŋ.tæ"},
		"São 3,50 metros.":    {"vˈiɾə.ɡu.læ", "sˌiŋ.kˈAŋ.tæ"},
		"Estamos em 2026.":    {"mˈiʊ", "vˈiŋ"},
	}
	for text, wants := range cases {
		got, err := Parse(text, "", nil)
		if err != nil {
			t.Fatalf("%q: %v", text, err)
		}
		for _, want := range wants {
			if !strings.Contains(got.Reading, want) {
				t.Errorf("%q: reading %q does not contain %q", text, got.Reading, want)
			}
		}
	}
}

func TestPortugueseMoraeAreSyllables(t *testing.T) {
	got, err := Parse("Bom dia, tudo bem?", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	var texts []string
	for _, mora := range got.Morae {
		texts = append(texts, mora.Text)
	}
	if joined := strings.Join(texts, " "); joined != "boŋ ʤi æ , tu dʊ bAŋ" {
		t.Fatalf("morae=%q", joined)
	}
	if got.Morae[0].Language != linguistics.LanguagePortuguese || !got.Morae[3].Pause {
		t.Fatalf("morae=%+v", got.Morae)
	}
}

func TestPortugueseNegativePercent(t *testing.T) {
	if got := Normalize("-5%"); got != "menos cinco por cento" {
		t.Fatalf("Normalize(\"-5%%\") = %q, want %q", got, "menos cinco por cento")
	}
	if got := Normalize("-12,5%"); got != "menos doze vírgula cinco por cento" {
		t.Fatalf("Normalize(\"-12,5%%\") = %q", got)
	}
	if _, err := Parse("-5%", "", nil); err != nil {
		t.Fatalf("Parse(\"-5%%\") failed: %v", err)
	}
}
