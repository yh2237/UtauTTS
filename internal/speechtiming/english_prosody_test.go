package speechtiming

import (
	"encoding/binary"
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

func TestLoadEnglishProsodyRejectsDuplicateVocab(t *testing.T) {
	header, err := json.Marshal(map[string]any{
		"__metadata__": map[string]string{
			"phones": "<pad> <bos> <eos> <pause> <unk> <unk>",
			"words":  "hello",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	data := make([]byte, 8+len(header))
	binary.LittleEndian.PutUint64(data[:8], uint64(len(header)))
	copy(data[8:], header)
	if _, err := LoadEnglishProsody(data); err == nil {
		t.Fatal("duplicate phone metadata was accepted")
	}
}

func BenchmarkEnglishProsodyCents(b *testing.B) {
	data, err := os.ReadFile("testdata/english-prosody.json")
	if err != nil {
		b.Fatal(err)
	}
	var cases []struct {
		Sentence EnglishSentence
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		b.Fatal(err)
	}
	model, err := DefaultEnglishProsody()
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_ = model.Cents(cases[0].Sentence)
	}
}
