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

func TestPredictJapaneseContextDuration(t *testing.T) {
	morae := testMorae("き", "は", "な")
	features := []prosody.FeatureFrame{{}, {"pos=助詞": 1}, {}}
	for _, test := range []struct {
		name string
		cfg  Config
		want []float64
	}{
		{"disabled", Config{ContextDurationStrength: 1}, nil},
		{"zero strength", Config{ContextDuration: true}, nil},
		{"half strength", Config{ContextDuration: true, ContextDurationStrength: 0.5}, []float64{1, 0.925, 1.1}},
		{"full strength", Config{ContextDuration: true, ContextDurationStrength: 1}, []float64{1, 0.85, 1.2}},
	} {
		got := predictJapaneseContextDuration(test.cfg, morae, features, false)
		if len(got) != len(test.want) {
			t.Fatalf("%s: predictions = %v", test.name, got)
		}
		for i, want := range test.want {
			if math.Abs(got[i].DurationFactor-want) > 1e-9 || got[i].PitchFactor != 1 {
				t.Errorf("%s: prediction %d = %+v, want factor %v", test.name, i, got[i], want)
			}
		}
	}
}
