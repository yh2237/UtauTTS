package tts

import (
	"testing"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/prosody"
)

func TestEnglishProfileStressDuration(t *testing.T) {
	morae := []linguistics.Mora{
		{Language: "en", WordIndex: 0, Text: "dh", Consonant: "dh", Phones: []linguistics.Phone{{Symbol: "dh", Role: "onset"}}},
		{Language: "en", WordIndex: 0, Text: "ah", Vowel: "ah", Stress: 0, StressKnown: true, Phones: []linguistics.Phone{{Symbol: "ah", Role: "nucleus"}}},
		{Language: "en", WordIndex: 1, Text: "w", Consonant: "w", Phones: []linguistics.Phone{{Symbol: "w", Role: "onset"}}},
		{Language: "en", WordIndex: 1, Text: "er", Vowel: "er", Stress: 1, StressKnown: true, Phones: []linguistics.Phone{{Symbol: "er", Role: "nucleus"}}},
		{Language: "en", WordIndex: 1, Text: "l", Consonant: "l", Phones: []linguistics.Phone{{Symbol: "l", Role: "coda"}}},
		{Language: "en", WordIndex: 1, Text: "d", Consonant: "d", WordEnd: true, Phones: []linguistics.Phone{{Symbol: "d", Role: "coda"}}},
	}
	cfg := Config{Text: "The world."}
	preds := englishProfile{}.AdjustPredictions(cfg, nil, morae, nil, nil)
	if len(preds) != len(morae) {
		t.Fatalf("got %d predictions, want %d", len(preds), len(morae))
	}
	if preds[1].DurationFactor >= 0.50 {
		t.Fatalf("unstressed function vowel duration = %.2f, want < 0.50", preds[1].DurationFactor)
	}
	if preds[3].DurationFactor <= 1.35 {
		t.Fatalf("stressed phrase-final vowel duration = %.2f, want > 1.35", preds[3].DurationFactor)
	}
	medial := englishProfile{}.AdjustPredictions(cfg, nil, append(morae,
		linguistics.Mora{Language: "en", WordIndex: 2, Text: "ih", Vowel: "ih", Stress: 1, StressKnown: true, WordEnd: true, Phones: []linguistics.Phone{{Symbol: "ih", Role: "nucleus"}}}), nil, nil)
	if preds[5].DurationFactor <= 1.5*medial[5].DurationFactor {
		t.Fatalf("final coda duration = %.2f, want > 1.5 times the medial %.2f", preds[5].DurationFactor, medial[5].DurationFactor)
	}
}

func TestEnglishProfilePitchCurveQuestionVsDeclarative(t *testing.T) {
	morae := []linguistics.Mora{
		{Language: "en", WordIndex: 0, Text: "k", Consonant: "k"},
		{Language: "en", WordIndex: 0, Text: "ae", Vowel: "ae", Stress: 1, StressKnown: true},
		{Language: "en", WordIndex: 1, Text: "y", Consonant: "y"},
		{Language: "en", WordIndex: 1, Text: "uw", Vowel: "uw", Stress: 0, StressKnown: true},
		{Language: "en", WordIndex: 2, Text: "hh", Consonant: "hh"},
		{Language: "en", WordIndex: 2, Text: "ih", Vowel: "ih", Stress: 1, StressKnown: true},
	}
	timings := []prosody.MoraTiming{
		{StartMS: 0, DurationMS: 60},
		{StartMS: 60, DurationMS: 120},
		{StartMS: 180, DurationMS: 50},
		{StartMS: 230, DurationMS: 80},
		{StartMS: 310, DurationMS: 60},
		{StartMS: 370, DurationMS: 160},
	}
	qCurve := englishProfile{}.DefaultPitchCurve(Config{Text: "Can you hear?", IntonationStrength: 1}, morae, timings, 550, true)
	dCurve := englishProfile{}.DefaultPitchCurve(Config{Text: "Can you hear.", IntonationStrength: 1}, morae, timings, 550, false)
	if qCurve == nil || dCurve == nil {
		t.Fatal("expected non-nil pitch curves")
	}
	qEnd := qCurve.Cents[len(qCurve.Cents)-1]
	dEnd := dCurve.Cents[len(dCurve.Cents)-1]
	if qEnd <= dEnd+150 {
		t.Fatalf("yes/no question end %.1fc should be much higher than declarative %.1fc", qEnd, dEnd)
	}
}

func TestEnglishPreFortisClipping(t *testing.T) {
	cat := []linguistics.Mora{
		{Language: "en", WordIndex: 0, Text: "k", Consonant: "k", Phones: []linguistics.Phone{{Symbol: "k", Role: "onset"}}},
		{Language: "en", WordIndex: 0, Text: "ae", Vowel: "ae", Stress: 1, StressKnown: true, Phones: []linguistics.Phone{{Symbol: "ae", Role: "nucleus"}}},
		{Language: "en", WordIndex: 0, Text: "t", Consonant: "t", WordEnd: true, Phones: []linguistics.Phone{{Symbol: "t", Role: "coda"}}},
	}
	cad := []linguistics.Mora{
		{Language: "en", WordIndex: 0, Text: "k", Consonant: "k", Phones: []linguistics.Phone{{Symbol: "k", Role: "onset"}}},
		{Language: "en", WordIndex: 0, Text: "ae", Vowel: "ae", Stress: 1, StressKnown: true, Phones: []linguistics.Phone{{Symbol: "ae", Role: "nucleus"}}},
		{Language: "en", WordIndex: 0, Text: "d", Consonant: "d", WordEnd: true, Phones: []linguistics.Phone{{Symbol: "d", Role: "coda"}}},
	}
	pCat := englishProfile{}.AdjustPredictions(Config{Text: "Cat."}, nil, cat, nil, nil)
	pCad := englishProfile{}.AdjustPredictions(Config{Text: "Cad."}, nil, cad, nil, nil)
	if pCat[1].DurationFactor >= pCad[1].DurationFactor {
		t.Fatalf("pre-fortis vowel %.2f should be shorter than pre-voiced vowel %.2f", pCat[1].DurationFactor, pCad[1].DurationFactor)
	}
}
