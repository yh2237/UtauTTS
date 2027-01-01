package tts

import (
	"math"
	"slices"
	"testing"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/prosody"
)

func testMorae(texts ...string) []linguistics.Mora {
	morae := make([]linguistics.Mora, len(texts))
	for i, text := range texts {
		morae[i] = linguistics.Mora{Text: text, Vowel: "a", Pause: text == ""}
	}
	return morae
}

func TestJapaneseContextDurationFactors(t *testing.T) {
	kihana := testMorae("き", "は", "な")
	for _, test := range []struct {
		name     string
		morae    []linguistics.Mora
		features []prosody.FeatureFrame
		question bool
		want     []float64
	}{
		{"accent phrase end and statement end", testMorae("は", "な"), []prosody.FeatureFrame{{"accent_phrase_end": 1}, {}}, false,
			[]float64{japaneseAccentPhraseEndFactor, japanesePhraseFinalFactor}},
		{"question only at the utterance end", testMorae("き", "は", "", "な"), []prosody.FeatureFrame{{"accent_phrase_start": 1}, {}, {}, {}}, true,
			[]float64{1, japanesePhraseFinalFactor, 1, japaneseQuestionFinalFactor}},
		{"no features", kihana, nil, false, []float64{1, 1, 1}},
		{"missing frames", kihana, []prosody.FeatureFrame{{"pos=助詞": 1}}, false, []float64{1, 1, 1}},
		{"no linguistic features", kihana, []prosody.FeatureFrame{{"marker": 1}, {"marker": 2}, {"marker": 3}}, false, []float64{1, 1, 1}},
	} {
		if got := japaneseContextDurationFactors(test.morae, test.features, test.question); !slices.Equal(got, test.want) {
			t.Errorf("%s: factors = %v, want %v", test.name, got, test.want)
		}
	}
}

func TestApplyJapaneseContextDuration(t *testing.T) {
	morae := testMorae("き", "は", "な")
	features := []prosody.FeatureFrame{{}, {"pos=助詞": 1}, {}}
	doubled := func() []prosody.Prediction {
		prediction := prosody.Prediction{DurationFactor: 2, PitchFactor: 1}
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
			if test.in == nil && result[0].PitchFactor != 1 {
				t.Fatalf("defaults not filled: %+v", result[0])
			}
		})
	}
}
