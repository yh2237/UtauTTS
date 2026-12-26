package phoneprosody

import (
	"encoding/json"
	"math"
	"os"
	"testing"
)

func TestEnglishMatchesPyTorch(t *testing.T) {
	data, err := os.ReadFile("testdata/english-prosody.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Text      string
		Sentence  Sentence
		LengthsMS []float64
		Cents     []float64
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	model, err := FromFile("en", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		lengths := model.LengthsMS(c.Sentence)
		startMS := 0.0
		for i, want := range c.LengthsMS {
			if math.Abs(lengths[i]-want) > .01 {
				t.Fatalf("%s: phone %d = %.3f ms, want %.3f", c.Text, i, lengths[i], want)
			}
			c.Sentence.Phones[i].StartMS, c.Sentence.Phones[i].EndMS = startMS, startMS+want
			startMS += want
		}
		cents := model.contour(c.Sentence)
		if len(cents) != len(c.Cents) {
			t.Fatalf("%s: got %d frames, want %d", c.Text, len(cents), len(c.Cents))
		}
		for i, want := range c.Cents {
			if math.Abs(cents[i]-want) > .05 {
				t.Fatalf("%s: frame %d = %.3f cents, want %.3f", c.Text, i, cents[i], want)
			}
		}
	}
}
