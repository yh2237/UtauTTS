package speechtiming

import (
	"encoding/json"
	"math"
	"os"
	"testing"
)

func TestEnglishProsodyMatchesPyTorch(t *testing.T) {
	data, err := os.ReadFile("testdata/english-prosody.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Text     string
		Sentence EnglishSentence
		Cents    []float64
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	model, err := DefaultEnglishProsody()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		got := model.Cents(c.Sentence)
		if len(got) != len(c.Cents) {
			t.Fatalf("%s: got %d frames, want %d", c.Text, len(got), len(c.Cents))
		}
		for i := range got {
			if math.Abs(got[i]-c.Cents[i]) > .05 {
				t.Fatalf("%s: frame %d = %.3f, want %.3f", c.Text, i, got[i], c.Cents[i])
			}
		}
	}
}
