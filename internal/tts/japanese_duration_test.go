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
	if math.Abs(factors[0]-japaneseAccentPhraseEndFactor) > 1e-9 {
		t.Fatalf("accent phrase end factor = %.4f, want %.4f", factors[0], japaneseAccentPhraseEndFactor)
	}
}

func TestJapaneseContextDurationFactorsQuestionFinalIsLongest(t *testing.T) {
	morae := testMorae("か")
	features := []prosody.FeatureFrame{{"accent_phrase_end": 1}}
	statement := japaneseContextDurationFactors(morae, features, false)
	question := japaneseContextDurationFactors(morae, features, true)
	if question[0] <= statement[0] || statement[0] <= 1 {
		t.Fatalf("statement = %.4f question = %.4f", statement[0], question[0])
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
	if factors[1] != japaneseClauseFinalFactor {
		t.Fatalf("internal pause factor = %.4f, want %.4f", factors[1], japaneseClauseFinalFactor)
	}
	if factors[2] != 1 {
		t.Fatalf("pause mora factor = %.4f, want 1", factors[2])
	}
	if factors[3] != japaneseQuestionFinalFactor {
		t.Fatalf("utterance final factor = %.4f, want %.4f", factors[3], japaneseQuestionFinalFactor)
	}
	if factors[0] != japanesePhraseStartFactor {
		t.Fatalf("phrase start factor = %.4f, want %.4f", factors[0], japanesePhraseStartFactor)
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

func TestApplyJapaneseContextDurationMultipliesExistingFactor(t *testing.T) {
	morae := testMorae("き", "は", "な")
	features := []prosody.FeatureFrame{{"accent_phrase_start": 1}, {"accent_phrase_end": 1}, {}}
	predictions := []prosody.Prediction{
		{DurationFactor: 2, PitchFactor: 1, EnergyFactor: 1},
		{DurationFactor: 2, PitchFactor: 1, EnergyFactor: 1},
		{DurationFactor: 2, PitchFactor: 1, EnergyFactor: 1},
	}
	for _, tc := range []struct {
		strength, want float64
	}{{0, 2}, {0.5, 2 * (1 + (japaneseAccentPhraseEndFactor-1)*0.5)}, {1, 2 * japaneseAccentPhraseEndFactor}} {
		input := append([]prosody.Prediction(nil), predictions...)
		result := applyJapaneseContextDuration(Config{ContextDuration: true, ContextDurationStrength: tc.strength}, morae, features, input, false)
		if math.Abs(result[1].DurationFactor-tc.want) > 1e-9 {
			t.Fatalf("strength %v: phrase end factor = %.4f, want %.4f", tc.strength, result[1].DurationFactor, tc.want)
		}
	}
}

func TestApplyJapaneseContextDurationIdentityAndDefaults(t *testing.T) {
	morae := testMorae("き", "は", "な")
	features := []prosody.FeatureFrame{{"accent_phrase_start": 1}, {"accent_phrase_end": 1}, {}}
	factors := func(factor float64) []prosody.Prediction {
		return []prosody.Prediction{
			{DurationFactor: factor, PitchFactor: 1, EnergyFactor: 1},
			{DurationFactor: factor, PitchFactor: 1, EnergyFactor: 1},
			{DurationFactor: factor, PitchFactor: 1, EnergyFactor: 1},
		}
	}
	tests := []struct {
		name string
		cfg  Config
		in   []prosody.Prediction
		want float64 // 句末（位置1）の倍率
	}{
		{"disabled", Config{ContextDuration: false, ContextDurationStrength: 1}, factors(2), 2},
		{"zero strength is identity", Config{ContextDuration: true}, factors(1), 1},
		{"full strength", Config{ContextDuration: true, ContextDurationStrength: 1}, factors(1), japaneseAccentPhraseEndFactor},
		{"fills missing predictions", Config{ContextDuration: true, ContextDurationStrength: 1}, nil, japaneseAccentPhraseEndFactor},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result := applyJapaneseContextDuration(test.cfg, morae, features, test.in, false)
			if len(result) != len(morae) {
				t.Fatalf("predictions length = %d, want %d", len(result), len(morae))
			}
			if math.Abs(result[1].DurationFactor-test.want) > 1e-9 {
				t.Fatalf("phrase end factor = %.4f, want %.4f", result[1].DurationFactor, test.want)
			}
			if test.in == nil && (result[0].PitchFactor != 1 || result[0].EnergyFactor != 1) {
				t.Fatalf("defaults not filled: %+v", result[0])
			}
		})
	}
}

func TestJapaneseContextDurationFactorsSokuon(t *testing.T) {
	morae := []linguistics.Mora{
		{Text: "き", Vowel: "i"},
		{Text: "っ", Vowel: "cl"},
		{Text: "て", Vowel: "e"},
	}
	factors := japaneseContextDurationFactors(morae, nil, false)
	if math.Abs(factors[0]-japanesePreSokuonFactor) > 1e-9 {
		t.Fatalf("pre-sokuon factor = %.4f, want %.4f", factors[0], japanesePreSokuonFactor)
	}
	if math.Abs(factors[1]-japaneseSokuonFactor) > 1e-9 {
		t.Fatalf("sokuon factor = %.4f, want %.4f", factors[1], japaneseSokuonFactor)
	}
	if factors[2] != 1 {
		t.Fatalf("following mora factor = %.4f, want 1", factors[2])
	}
}

func TestJapaneseContextDurationFactorsSokuonAfterPauseIsNotPreSokuon(t *testing.T) {
	morae := []linguistics.Mora{
		{Text: "き", Vowel: "i"},
		{Pause: true},
		{Text: "っ", Vowel: "cl"},
		{Text: "て", Vowel: "e"},
	}
	factors := japaneseContextDurationFactors(morae, nil, false)
	if factors[0] != 1 {
		t.Fatalf("mora before pause got pre-sokuon factor %.4f, want 1", factors[0])
	}
	if math.Abs(factors[2]-japaneseSokuonFactor) > 1e-9 {
		t.Fatalf("sokuon after pause factor = %.4f, want %.4f", factors[2], japaneseSokuonFactor)
	}
}

func TestJapaneseContextDurationFactorsPhraseStartShortens(t *testing.T) {
	morae := testMorae("あ", "い")
	features := []prosody.FeatureFrame{{"accent_phrase_start": 1}, {}}
	factors := japaneseContextDurationFactors(morae, features, false)
	if math.Abs(factors[0]-japanesePhraseStartFactor) > 1e-9 {
		t.Fatalf("phrase start factor = %.4f, want %.4f", factors[0], japanesePhraseStartFactor)
	}
	if math.Abs(factors[1]-japanesePhraseFinalFactor) > 1e-9 {
		t.Fatalf("utterance final factor = %.4f, want %.4f", factors[1], japanesePhraseFinalFactor)
	}
}

func TestApplyJapaneseContextDurationStrengthStaysPositive(t *testing.T) {
	morae := []linguistics.Mora{{Text: "き", Vowel: "i"}, {Text: "っ", Vowel: "cl"}}
	input := []prosody.Prediction{{DurationFactor: 1}, {DurationFactor: 1}}
	result := applyJapaneseContextDuration(Config{ContextDuration: true, ContextDurationStrength: MaxCorrectionStrength}, morae, nil, input, false)
	for index, prediction := range result {
		if prediction.DurationFactor <= 0 || math.IsNaN(prediction.DurationFactor) {
			t.Fatalf("prediction %d duration factor = %v, want positive", index, prediction.DurationFactor)
		}
	}
	if math.Abs(result[0].DurationFactor-japaneseMinAdjustedContextFactor) > 1e-9 {
		t.Fatalf("clamped pre-sokuon factor = %.4f, want %.4f", result[0].DurationFactor, japaneseMinAdjustedContextFactor)
	}
}
