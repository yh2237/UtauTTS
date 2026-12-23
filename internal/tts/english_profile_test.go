package tts

import (
	"math"
	"testing"

	"github.com/yh2237/UtauTTS/internal/g2p/en"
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
	end := func(text string, question bool) float64 {
		u, err := en.Parse(linguistics.PhonemizerEnglish, text, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		cfg := Config{Text: text, IntonationStrength: 4}
		timings := make([]prosody.MoraTiming, len(u.Morae))
		cursor := 0.0
		for i, p := range (englishProfile{}).AdjustPredictions(cfg, nil, u.Morae, nil, nil) {
			if !u.Morae[i].Pause {
				timings[i] = prosody.MoraTiming{StartMS: cursor, DurationMS: p.DurationFactor * 120}
				cursor += timings[i].DurationMS
			} else {
				timings[i] = prosody.MoraTiming{StartMS: cursor}
			}
		}
		curve, err := englishProfile{}.DefaultPitchCurve(cfg, u.Morae, timings, cursor, question)
		if err != nil {
			t.Fatal(err)
		}
		if curve == nil {
			t.Fatal("expected non-nil pitch curve")
		}
		return curve.Cents[len(curve.Cents)-1]
	}
	question, statement := end("Can you hear me?", true), end("Can you hear me.", false)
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
	pCat := englishProfile{}.AdjustPredictions(Config{Text: "Cat."}, nil, cat, nil, nil)
	pCad := englishProfile{}.AdjustPredictions(Config{Text: "Cad."}, nil, cad, nil, nil)
	if pCat[1].DurationFactor >= pCad[1].DurationFactor {
		t.Fatalf("pre-fortis vowel %.2f should be shorter than pre-voiced vowel %.2f", pCat[1].DurationFactor, pCad[1].DurationFactor)
	}
}

func TestEnglishPhonesPlaceSyllableOnsetsBeforeNotes(t *testing.T) {
	phone := func(symbol, role string) linguistics.Phone { return linguistics.Phone{Symbol: symbol, Role: role} }
	morae := []linguistics.Mora{
		{Language: "en", Text: "k ey p", Vowel: "ey", Stress: 1, Phones: []linguistics.Phone{phone("k", "onset"), phone("ey", "nucleus"), phone("p", "coda")}},
		{Language: "en", WordIndex: 1, Text: "k aa d", Vowel: "aa", Stress: 1, Phones: []linguistics.Phone{phone("k", "onset"), phone("aa", "nucleus"), phone("d", "coda")}},
	}
	phones := englishPhones(Config{Text: "Cape Cod."}, morae, []prosody.MoraTiming{{StartMS: 0, DurationMS: 220}, {StartMS: 220, DurationMS: 250}})
	if len(phones) != 6 || phones[0].startMS >= 0 || phones[1].startMS != 0 || phones[3].startMS <= phones[2].startMS ||
		math.Abs(phones[4].startMS-220) > 1e-6 || math.Abs(phones[5].endMS-470) > 1e-6 {
		t.Fatalf("got %+v", phones)
	}
}
