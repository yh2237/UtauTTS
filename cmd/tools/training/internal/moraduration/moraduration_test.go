package moraduration

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/yh2237/UtauTTS/internal/prosody"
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

func TestSplitIsDeterministic(t *testing.T) {
	records := make([]Record, 0, 20)
	for index := 0; index < 20; index++ {
		records = append(records, Record{Version: 1, ID: string(rune('A' + index)), Tokens: []Token{{Mora: "あ", Vowel: "a", DurationMS: 100}}})
	}
	train, validation, test := Split(records, true)
	if len(train)+len(validation)+len(test) != len(records) || len(validation) == 0 || len(test) == 0 {
		t.Fatalf("unexpected split sizes: %d/%d/%d", len(train), len(validation), len(test))
	}
	train2, validation2, test2 := Split(records, true)
	if len(train2) != len(train) || len(validation2) != len(validation) || len(test2) != len(test) {
		t.Fatal("split is not deterministic")
	}
}

func TestEvaluateUsesRuntimeModel(t *testing.T) {
	vocabulary := prosody.DurationVocabulary{
		Mora:       []string{"<unk>", "<none>", "<pause>", "<bos>", "<eos>", "あ"},
		Vowel:      []string{"<unk>", "<none>", "<pause>", "<bos>", "<eos>", "a"},
		AccentType: []string{"<unk>", "<none>", "heiban"},
	}
	dim := prosody.DurationFeatureDimension(vocabulary)
	model := &prosody.MoraDurationModel{
		Format: prosody.MoraDurationFormatV1, Version: prosody.MoraDurationVersion,
		Vocabulary: vocabulary, Hidden: 1, Kernel: 3,
		Blocks: []prosody.MoraDurationBlock{{
			Dilation: 1, Weight: make([]float64, 3), Bias: []float64{0},
			NormWeight: []float64{1}, NormBias: []float64{0},
		}},
		InputWeight: make([]float64, dim), InputBias: []float64{0},
		OutputWeight: []float64{0}, OutputBias: 0, MaxLogFactor: math.Log(3),
	}
	if err := model.Validate(); err != nil {
		t.Fatal(err)
	}
	record := Record{Version: 1, ID: "sample", Tokens: []Token{{Mora: "あ", Vowel: "a", DurationMS: 120}}}
	evaluation, err := Evaluate(model, []Record{record})
	if err != nil {
		t.Fatal(err)
	}
	if evaluation.Records != 1 || evaluation.SpokenTokens != 1 || evaluation.SpokenMAEMS != 0 || evaluation.BaselineSpokenMAEMS != 0 {
		t.Fatalf("evaluation = %+v", evaluation)
	}
}

func TestLoadRecords(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.jsonl")
	data := `{"version":1,"id":"a","text":"あ","tokens":[{"mora":"あ","vowel":"a","duration_ms":100}]}` + "\n"
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	records, err := LoadRecords(path)
	if err != nil || len(records) != 1 || records[0].ID != "a" {
		t.Fatalf("records = %+v, err = %v", records, err)
	}
}
