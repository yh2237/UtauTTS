package tts

import (
	"math"
	"testing"

	"github.com/yh2237/UtauTTS/internal/g2p/en"
	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/plan"
)

func englishFactors(t *testing.T, text string, morae []linguistics.Mora) []float64 {
	t.Helper()
	computed, err := predictMorae(Config{Text: text}, englishProfile{}, nil, morae, nil)
	predictions := computed.predictions
	if err != nil {
		t.Fatal(err)
	}
	factors := make([]float64, len(predictions))
	for i, p := range predictions {
		factors[i] = p.DurationFactor
	}
	return factors
}

func TestEnglishProfileStressDuration(t *testing.T) {
	morae := []linguistics.Mora{
		{Language: "en", WordIndex: 0, Text: "dh", Consonant: "dh", Phones: []linguistics.Phone{{Symbol: "dh", Role: "onset"}}},
		{Language: "en", WordIndex: 0, Text: "ah", Vowel: "ah", Stress: 0, StressKnown: true, Phones: []linguistics.Phone{{Symbol: "ah", Role: "nucleus"}}},
		{Language: "en", WordIndex: 1, Text: "w", Consonant: "w", Phones: []linguistics.Phone{{Symbol: "w", Role: "onset"}}},
		{Language: "en", WordIndex: 1, Text: "er", Vowel: "er", Stress: 1, StressKnown: true, Phones: []linguistics.Phone{{Symbol: "er", Role: "nucleus"}}},
		{Language: "en", WordIndex: 1, Text: "l", Consonant: "l", Phones: []linguistics.Phone{{Symbol: "l", Role: "coda"}}},
		{Language: "en", WordIndex: 1, Text: "d", Consonant: "d", WordEnd: true, Phones: []linguistics.Phone{{Symbol: "d", Role: "coda"}}},
	}
	preds := englishFactors(t, "The world.", morae)
	if len(preds) != len(morae) {
		t.Fatalf("got %d predictions, want %d", len(preds), len(morae))
	}
	if preds[1] >= 0.50 {
		t.Fatalf("unstressed function vowel duration = %.2f, want < 0.50", preds[1])
	}
	if preds[3] <= 2*preds[1] {
		t.Fatalf("stressed phrase-final vowel duration = %.2f, want > 2 times the unstressed %.2f", preds[3], preds[1])
	}
	medial := englishFactors(t, "The world is.", append(morae,
		linguistics.Mora{Language: "en", WordIndex: 2, Text: "ih", Vowel: "ih", Stress: 1, StressKnown: true, WordEnd: true, Phones: []linguistics.Phone{{Symbol: "ih", Role: "nucleus"}}}))
	if preds[5] <= 1.5*medial[5] {
		t.Fatalf("final coda duration = %.2f, want > 1.5 times the medial %.2f", preds[5], medial[5])
	}
}

func TestEnglishProfilePitchCurveQuestionVsDeclarative(t *testing.T) {
	end := func(text string) float64 {
		u, err := en.Parse(linguistics.PhonemizerEnglish, text, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		cfg := Config{Text: text, IntonationStrength: 4, MoraDurationMS: plan.DefaultMoraDurationMS}
		computed, err := predictMorae(cfg, englishProfile{}, nil, u.Morae, nil)
		if err != nil {
			t.Fatal(err)
		}
		p, err := plan.Outline(u.Morae, planConfig(cfg, englishProfile{}, u, computed))
		if err != nil {
			t.Fatal(err)
		}
		curve, err := englishProfile{}.DefaultPitchCurve(cfg, p, p.DurationMS)
		if err != nil {
			t.Fatal(err)
		}
		if curve == nil {
			t.Fatal("expected non-nil pitch curve")
		}
		return curve.Cents[len(curve.Cents)-1]
	}
	question, statement := end("Can you hear me?"), end("Can you hear me.")
	if question <= statement+300 {
		t.Fatalf("yes/no question end %.1fc should be much higher than declarative %.1fc", question, statement)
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
	pCat, pCad := englishFactors(t, "Cat.", cat), englishFactors(t, "Cad.", cad)
	if pCat[1] >= pCad[1] {
		t.Fatalf("pre-fortis vowel %.2f should be shorter than pre-voiced vowel %.2f", pCat[1], pCad[1])
	}
}

func TestEnglishPhonesPlaceSyllableOnsetsBeforeNotes(t *testing.T) {
	phone := func(symbol, role string) linguistics.Phone { return linguistics.Phone{Symbol: symbol, Role: role} }
	morae := []linguistics.Mora{
		{Language: "en", Text: "k ey p", Vowel: "ey", Stress: 1, Phones: []linguistics.Phone{phone("k", "onset"), phone("ey", "nucleus"), phone("p", "coda")}},
		{Language: "en", WordIndex: 1, Text: "k aa d", Vowel: "aa", Stress: 1, Phones: []linguistics.Phone{phone("k", "onset"), phone("aa", "nucleus"), phone("d", "coda")}},
	}
	cfg := Config{Text: "Cape Cod."}
	lengths, err := englishProfile{}.PhoneLengthsMS(cfg, morae)
	if err != nil {
		t.Fatal(err)
	}
	p, err := plan.Outline(morae, plan.Config{MoraDurationsMS: []float64{220, 250}, PhoneLengthsMS: lengths})
	if err != nil {
		t.Fatal(err)
	}
	phones, _ := englishTimedPhones(cfg, p)
	if len(phones) != 6 || phones[0].StartMS >= 0 || phones[1].StartMS != 0 || phones[3].StartMS <= phones[2].StartMS ||
		math.Abs(phones[4].StartMS-220) > 1e-6 || math.Abs(phones[5].EndMS-470) > 1e-6 {
		t.Fatalf("got %+v", phones)
	}
}
