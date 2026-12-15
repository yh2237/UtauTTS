package zh

import (
	"testing"
)

func TestFormatUniG2PPinyinReading(t *testing.T) {
	tests := map[string]string{
		"zhe4 shi4 yi1 tiao2 。": "zhe4 shi4 yi1 tiao2 |",
		"ni3 hao3 ，":            "ni3 hao3 |",
		"ni3 hao3":              "ni3 hao3",
	}
	for input, want := range tests {
		if got := formatUniG2PPinyinReading(input); got != want {
			t.Errorf("%q = %q, want %q", input, got, want)
		}
	}
}

func TestParseReadingDoesNotInferLexicon(t *testing.T) {
	utterance, err := ParseReading("银行", "yin2 hang2 |")
	if err != nil {
		t.Fatal(err)
	}
	if utterance.Reading != "yin2 hang2 |" {
		t.Fatalf("reading = %q", utterance.Reading)
	}
	if len(utterance.Morae) != 3 || !utterance.Morae[2].Pause {
		t.Fatalf("morae = %#v", utterance.Morae)
	}
	if utterance.Morae[0].SourceText != "" || utterance.Morae[1].SourceText != "" {
		t.Fatalf("mora metadata came from inferred lexicon: %#v", utterance.Morae)
	}
	if utterance.Morae[1].WordIndex != 1 || !utterance.Morae[1].WordEnd {
		t.Fatalf("mora metadata came from inferred lexicon: %#v", utterance.Morae[1])
	}
}
