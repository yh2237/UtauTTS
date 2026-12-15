package en

import (
	"testing"

	"github.com/yh2237/UtauTTS/internal/linguistics"
)

func TestFormatUniG2PEnglishReading(t *testing.T) {
	tests := map[string]string{
		"DH IH1 S / IH1 Z / AH0 / T EH1 S T / M EH1 S AH0 JH / IH0 N / IH1 NG G L IH0 SH .": "DH IH1 S | IH1 Z | AH0 | T EH1 S T | M EH1 S AH0 JH | IH0 N | IH1 NG G L IH0 SH | SP",
		"HH AH0 L OW1 , W ER1 L D !": "HH AH0 L OW1 | SP | W ER1 L D | SP",
		". HH AH0 L OW1":             "HH AH0 L OW1",
		"HH AH0 L OW1 / /":           "HH AH0 L OW1",
		"P AY1 T AO2 R KH":           "P AY1 T AO2 R CH",
	}
	for input, want := range tests {
		got, err := formatUniG2PEnglishReading(input)
		if err != nil {
			t.Fatalf("%q: %v", input, err)
		}
		if got != want {
			t.Errorf("%q = %q, want %q", input, got, want)
		}
	}
	if _, err := formatUniG2PEnglishReading("."); err == nil {
		t.Fatal("expected error for reading without words")
	}
}

func TestParsePronunciationUsesExplicitReading(t *testing.T) {
	reading := "DH IH1 S | IH1 Z | AH0 | T EH1 S T | SP"
	utterance, err := ParsePronunciation(linguistics.PhonemizerEnglish, "This is a test.", reading)
	if err != nil {
		t.Fatal(err)
	}
	if utterance.Reading != reading || utterance.Automatic != "" {
		t.Fatalf("reading = %q, automatic = %q", utterance.Reading, utterance.Automatic)
	}
	if len(utterance.Morae) == 0 {
		t.Fatal("no morae")
	}
}
