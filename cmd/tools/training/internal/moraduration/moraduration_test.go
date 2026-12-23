package moraduration

import (
	"math"
	"testing"
)

func TestBuildExampleNormalizesSpokenDurations(t *testing.T) {
	record := Record{
		Version: 1, ID: "sample", Text: "あい。",
		Tokens: []Token{
			{Mora: "あ", Vowel: "a", DurationMS: 100, AccentLength: 2, AccentPosition: 1, AccentNucleus: 0, AccentHigh: false, AccentStart: true},
			{Mora: "い", Vowel: "i", DurationMS: 200, AccentLength: 2, AccentPosition: 2, AccentNucleus: 0, AccentHigh: true, AccentEnd: true},
			{Pause: true, DurationMS: 180},
		},
	}
	example, err := BuildExample(record)
	if err != nil {
		t.Fatal(err)
	}
	if example.SpokenBase != 150 {
		t.Fatalf("spoken base = %v, want 150", example.SpokenBase)
	}
	if len(example.Targets) != 3 || math.Abs(example.Targets[0]-math.Log(100.0/150.0)) > 1e-9 ||
		math.Abs(example.Targets[1]-math.Log(200.0/150.0)) > 1e-9 || math.Abs(example.Targets[2]) > 1e-9 {
		t.Fatalf("targets = %v", example.Targets)
	}
	if example.Input.Morae[0].AccentType != "heiban" || example.Input.Morae[0].AccentPosition != 0.5 || example.Input.Morae[1].AccentFromEnd != 0 {
		t.Fatalf("accent conversion = %+v", example.Input.Morae)
	}
	if !example.Mask[0] || !example.Mask[1] || !example.Mask[2] {
		t.Fatalf("mask = %v", example.Mask)
	}
}

func TestSplitKeepsEveryRecord(t *testing.T) {
	records := make([]Record, 0, 20)
	for index := 0; index < 20; index++ {
		records = append(records, Record{Version: 1, ID: string(rune('A' + index)), Tokens: []Token{{Mora: "あ", Vowel: "a", DurationMS: 100}}})
	}
	train, validation, test := Split(records, true)
	if len(train)+len(validation)+len(test) != len(records) || len(validation) == 0 || len(test) == 0 {
		t.Fatalf("unexpected split sizes: %d/%d/%d", len(train), len(validation), len(test))
	}
}
