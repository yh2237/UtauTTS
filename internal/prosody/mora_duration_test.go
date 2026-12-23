package prosody

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/yh2237/UtauTTS/internal/linguistics"
)

func testDurationModel(t *testing.T) *MoraDurationModel {
	t.Helper()
	vocabulary := DurationVocabulary{
		Mora:       []string{"<unk>", "<none>", "<pause>", "<bos>", "<eos>", "あ", "い"},
		Vowel:      []string{"<unk>", "<none>", "<pause>", "<bos>", "<eos>", "a", "i"},
		AccentType: []string{"<unk>", "<none>", "heiban", "before", "nucleus", "after"},
	}
	dim := DurationFeatureDimension(vocabulary)
	model := &MoraDurationModel{
		Format:     MoraDurationFormatV1,
		Version:    MoraDurationVersion,
		Vocabulary: vocabulary,
		Hidden:     2, Kernel: 3,
		Blocks: []MoraDurationBlock{{
			Dilation:   1,
			Weight:     make([]float64, 2*2*3),
			Bias:       make([]float64, 2),
			NormWeight: []float64{1, 1},
			NormBias:   []float64{0, 0},
		}},
		InputWeight:  make([]float64, 2*dim),
		InputBias:    make([]float64, 2),
		NormEps:      1e-5,
		OutputWeight: make([]float64, 2),
		OutputBias:   0.5,
		MaxLogFactor: math.Log(3),
	}
	if err := model.Validate(); err != nil {
		t.Fatal(err)
	}
	return model
}

func TestMoraDurationModelPredictsRelativeFactors(t *testing.T) {
	model := testDurationModel(t)
	input := DurationInput{Morae: []DurationMora{
		{Text: "あ", Vowel: "a", AccentType: "heiban"},
		{Text: "い", Vowel: "i", AccentType: "heiban"},
		{Pause: true},
	}}
	factors := model.Predict(input)
	if len(factors) != 3 {
		t.Fatalf("factors = %v", factors)
	}
	if math.Abs(factors[0]-1) > 1e-9 || math.Abs(factors[1]-1) > 1e-9 {
		t.Fatalf("spoken morae were not centered: %v", factors)
	}
	if math.Abs(factors[2]-math.Exp(0.5)) > 1e-9 {
		t.Fatalf("pause factor = %v, want %v", factors[2], math.Exp(0.5))
	}
}

func TestMoraDurationModelValidation(t *testing.T) {
	valid := testDurationModel(t)
	broken := *valid
	broken.Format = "other"
	if err := broken.Validate(); err == nil {
		t.Fatal("wrong format accepted")
	}
	broken = *valid
	broken.InputWeight = broken.InputWeight[:len(broken.InputWeight)-1]
	if err := broken.Validate(); err == nil {
		t.Fatal("truncated input weights accepted")
	}
	broken = *valid
	broken.Blocks[0].Dilation = 0
	if err := broken.Validate(); err == nil {
		t.Fatal("zero dilation accepted")
	}
}

func TestProsodyModelCarriesMoraDurationHead(t *testing.T) {
	duration := testDurationModel(t)
	model := &Model{
		Version: FramePitchModelVersion, FeatureVersion: 1, Mode: "intonation_frame_tcn_accent_bounded",
		FramePitch: &FramePitchModel{
			FeatureNames: []string{"frame_position"}, InputWeights: [][]float64{{0}}, InputBias: []float64{0},
			OutputWeight: []float64{0}, FrameMS: 10, LowCents: -60, HighCents: 60,
		},
		MoraDuration: duration,
	}
	data, err := json.Marshal(model)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := ParseModel(data)
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.HasMoraDuration() || loaded.MoraDuration == nil {
		t.Fatal("mora duration head was not loaded")
	}
	morae := []linguistics.Mora{{Text: "あ", Vowel: "a"}, {Pause: true}}
	features := []FeatureFrame{{"accent_high": 1, "accent_type=heiban": 1}, {}}
	predictions := loaded.PredictMorae(morae, features, false)
	if len(predictions) != 2 || math.Abs(predictions[0].DurationFactor-1) > 1e-9 || math.Abs(predictions[1].DurationFactor-math.Exp(0.5)) > 1e-9 {
		t.Fatalf("predictions = %+v", predictions)
	}
	input := DurationInputFromMorae(morae, features, true)
	if !input.Question || !input.Morae[0].AccentHigh || input.Morae[0].AccentType != "heiban" {
		t.Fatalf("duration input = %+v", input)
	}
}

func TestLoadMoraDurationModelSupportsWrapper(t *testing.T) {
	model := testDurationModel(t)
	standalone, err := json.Marshal(model)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseMoraDurationModel(standalone)
	if err != nil || parsed.Hidden != model.Hidden {
		t.Fatalf("standalone parse: %+v, %v", parsed, err)
	}
	wrapper, err := json.Marshal(map[string]any{"mora_duration": model})
	if err != nil {
		t.Fatal(err)
	}
	parsed, err = ParseMoraDurationModel(wrapper)
	if err != nil || parsed.Hidden != model.Hidden {
		t.Fatalf("wrapper parse: %+v, %v", parsed, err)
	}
}

func BenchmarkMoraDurationPredict(b *testing.B) {
	model := testDurationModel(&testing.T{})
	morae := make([]DurationMora, 100)
	for i := range morae {
		morae[i] = DurationMora{Text: "あ", Vowel: "a", AccentType: "heiban"}
	}
	input := DurationInput{Morae: morae}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if out := model.Predict(input); len(out) != len(morae) {
			b.Fatalf("len(out) = %d", len(out))
		}
	}
}
