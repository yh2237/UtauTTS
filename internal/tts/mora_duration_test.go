package tts

import (
	"reflect"
	"testing"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/prosody"
)

func TestJapaneseProfileSkipsContextDurationHeuristicWithLearnedDuration(t *testing.T) {
	morae := []linguistics.Mora{{Text: "あ", Vowel: "a"}, {Text: "い", Vowel: "i"}}
	features := []prosody.FeatureFrame{{"word_start": 1}, {"accent_phrase_end": 1}}
	input := func() []prosody.Prediction {
		return []prosody.Prediction{
			{DurationFactor: 1.4, PitchFactor: 1, EnergyFactor: 1},
			{DurationFactor: 0.7, PitchFactor: 1, EnergyFactor: 1},
		}
	}
	cfg := Config{ContextDuration: true, ContextDurationStrength: 1}
	legacy := (japaneseProfile{}).AdjustPredictions(cfg, nil, morae, input(), features, nil)
	if reflect.DeepEqual(legacy, input()) {
		t.Fatal("legacy context duration heuristic did not change predictions")
	}
	model := &prosody.Model{MoraDuration: &prosody.MoraDurationModel{}}
	learned := (japaneseProfile{}).AdjustPredictions(cfg, model, morae, input(), features, nil)
	if !reflect.DeepEqual(learned, input()) {
		t.Fatalf("learned duration predictions were adjusted by heuristic: %+v", learned)
	}
}
