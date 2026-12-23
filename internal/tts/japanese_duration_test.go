package tts

import (
	"math"
	"testing"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/prosody"
)

func testMorae(texts ...string) []linguistics.Mora {
	morae := make([]linguistics.Mora, len(texts))
	for i, text := range texts {
		morae[i] = linguistics.Mora{Text: text, Vowel: "a"}
	}
	return morae
}

func TestJapaneseContextDurationFactorsAccentPhraseEndIsLong(t *testing.T) {
	morae := testMorae("は", "な")
	features := []prosody.FeatureFrame{
		{"accent_phrase_end": 1},
		{},
	}
	factors := japaneseContextDurationFactors(morae, features, false)
	if factors[0] <= 1 {
		t.Fatalf("accent phrase end factor = %.4f, want > 1", factors[0])
	}
	if factors[1] != japanesePhraseFinalFactor {
		t.Fatalf("statement final factor = %.4f, want %.4f", factors[1], japanesePhraseFinalFactor)
	}
}

func TestJapaneseContextDurationFactorsQuestionOnlyAtUtteranceEnd(t *testing.T) {
	morae := []linguistics.Mora{
		{Text: "き", Vowel: "i"},
		{Text: "は", Vowel: "a"},
		{Pause: true},
		{Text: "な", Vowel: "a"},
	}
	features := []prosody.FeatureFrame{{"accent_phrase_start": 1}, {}, {}, {}}
	factors := japaneseContextDurationFactors(morae, features, true)
	if factors[1] != japanesePhraseFinalFactor {
		t.Fatalf("internal pause factor = %.4f, want %.4f", factors[1], japanesePhraseFinalFactor)
	}
	if factors[2] != 1 {
		t.Fatalf("pause mora factor = %.4f, want 1", factors[2])
	}
	if factors[3] != japaneseQuestionFinalFactor {
		t.Fatalf("utterance final factor = %.4f, want %.4f", factors[3], japaneseQuestionFinalFactor)
	}
}

func TestJapaneseContextDurationFactorsIdentityWithoutFeatures(t *testing.T) {
	morae := testMorae("き", "は", "な")
	for _, features := range [][]prosody.FeatureFrame{
		nil,
		{},
		{{"pos=助詞": 1}},
		{{"marker": 1}, {"marker": 2}, {"marker": 3}},
	} {
		factors := japaneseContextDurationFactors(morae, features, false)
		if len(factors) != len(morae) {
			t.Fatalf("factors length = %d, want %d", len(factors), len(morae))
		}
		for i, factor := range factors {
			if factor != 1 {
				t.Fatalf("features %v: factor[%d] = %.4f, want 1", features, i, factor)
			}
		}
	}
}

func TestApplyJapaneseContextDuration(t *testing.T) {
	morae := testMorae("き", "は", "な")
	features := []prosody.FeatureFrame{{}, {"pos=助詞": 1}, {}}
	doubled := func() []prosody.Prediction {
		prediction := prosody.Prediction{DurationFactor: 2, PitchFactor: 1, EnergyFactor: 1}
		return []prosody.Prediction{prediction, prediction, prediction}
	}
	tests := []struct {
		name string
		cfg  Config
		in   []prosody.Prediction
		want float64 // 助詞（位置1）の倍率
	}{
		{"disabled", Config{ContextDuration: false, ContextDurationStrength: 1}, doubled(), 2},
		{"zero strength", Config{ContextDuration: true}, doubled(), 2},
		{"half strength", Config{ContextDuration: true, ContextDurationStrength: 0.5}, doubled(), 1.85},
		{"full strength", Config{ContextDuration: true, ContextDurationStrength: 1}, doubled(), 1.7},
		{"fills missing predictions", Config{ContextDuration: true, ContextDurationStrength: 1}, nil, japaneseParticleFactor},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result := applyJapaneseContextDuration(test.cfg, morae, features, test.in, false)
			if len(result) != len(morae) {
				t.Fatalf("predictions length = %d, want %d", len(result), len(morae))
			}
			if math.Abs(result[1].DurationFactor-test.want) > 1e-9 {
				t.Fatalf("particle factor = %.4f, want %.4f", result[1].DurationFactor, test.want)
			}
			if test.in == nil && (result[0].PitchFactor != 1 || result[0].EnergyFactor != 1) {
				t.Fatalf("defaults not filled: %+v", result[0])
			}
		})
	}
}
