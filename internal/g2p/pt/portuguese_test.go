package pt

import (
	"strings"
	"testing"

	"github.com/yh2237/UtauTTS/internal/linguistics"
)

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
		"advogado":                        "ˌa.ʤi.vo.ɡˈa.dʊ",
		"ritmo":                           "xˈi.ʧi.mʊ",
		"novo":                            "nˈo.vʊ",
		"novos":                           "nˈɔ.vʊs",
		"certamente":                      "sˌɛɾə.tæ.mˈAŋ.ʧy",
		"Você quer tomar um café comigo?": "vo.sˌe kˈɛr to.mˈaɾ ũŋ ka.fˈɛ kˌo.mˈi.ɡʊ ?",
		"O avião sai às oito horas.":      "u ˌa.vi.ˈɐ̃ʊ̃ sˈI aːz ˈoɪ.tw ˈɔ.ɾæs .",
	}
	for text, want := range cases {
		got, err := analyzer.Reading(text, nil)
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
		"O preço é R$ 3,50.":  {"trˈes xe.ˈIz", "sˌiŋ.kwˈAŋ.tæ"},
		"Custa R$ 1.000,00.":  {"mˈiʊ xe.ˈIs"},
		"O preço é US$ 3,50.": {"trˈez dˈɔ.læ.ɾyz", "sˌiŋ.kwˈAŋ.tæ"},
		"São 3,50 metros.":    {"vˈiɾə.ɡu.læ", "sˌiŋ.kwˈAŋ.tæ"},
		"Dura 30min.":         {"mˌi.nˈu.tʊs"},
		"Fico 2 noites.":      {"dˈu.æz"},
		"Estamos em 2026.":    {"mˈiʊ", "vˈiŋ"},
		"São 14h30.":          {"kˌa.tˈoɾə.zj i trˈiŋ.tæ"},
		"No séc. XX.":         {"sˈɛ.ku.lʊ vˈiŋ.ʧy"},
		"Moro no 2º andar.":   {"nʊ sˌe.ɡ", "dw"},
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

func TestPortugueseNormalize(t *testing.T) {
	for text, want := range map[string]string{
		"1.234":                   "mil duzentos e trinta e quatro",
		"1.200":                   "mil e duzentos",
		"1.000.000":               "um milhão",
		"1.000.000.000.000":       "um" + strings.Repeat(" zero", 12),
		"R$ 1,00":                 "um real",
		"R$ 0,50":                 "cinquenta centavos",
		"€ 2,00":                  "dois euros",
		"50%":                     "cinquenta por cento",
		"-5%":                     "menos cinco por cento",
		"-12,5%":                  "menos doze vírgula cinco por cento",
		"O 1º lugar.":             "O primeiro lugar.",
		"A 22.ª vez.":             "A vigésima segunda vez.",
		"O 100º gol.":             "O centésimo gol.",
		"A 250ª edição.":          "A duzentas e cinquenta edição.",
		"Faz 25ºC.":               "Faz vinte e cinco graus.",
		"A Dr.ª Ana e a Mª José.": "A doutora Ana e a Maria José.",
		"A COVID-19 chegou.":      "A COVID dezenove chegou.",
		"De 10-20 dias.":          "De dez vinte dias.",
		"Faz -5 graus.":           "Faz menos cinco graus.",
	} {
		if got := Normalize(text); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", text, got, want)
		}
		if _, err := Parse(text, "", nil); err != nil {
			t.Errorf("%q: %v", text, err)
		}
	}
}
