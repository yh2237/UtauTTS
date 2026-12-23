package base

import (
	"testing"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/plan"
)

func TestFormatProfileMixesContinuousPlans(t *testing.T) {
	for _, test := range []struct {
		name string
		plan *plan.Plan
		want bool
	}{
		{"japanese", &plan.Plan{Phonemizer: "ja-kana"}, true},
		{"japanese single CV", &plan.Plan{Phonemizer: "ja-kana", SingleCV: true}, false},
		{"unspecified", &plan.Plan{}, true},
		{"nil", nil, false},
		{"unknown phonemizer", &plan.Plan{Phonemizer: "unknown"}, false},
		{"other language", &plan.Plan{Language: "zh"}, false},
		{"english", &plan.Plan{Phonemizer: "en-vccv"}, false},
	} {
		if got := FormatProfileFor(test.plan).ContinuousMix; got != test.want {
			t.Errorf("%s: continuous mix = %v, want %v", test.name, got, test.want)
		}
	}
}

func TestFormatProfileAdaptsDeltaAndCVWithoutAffectingVCCVOrJapanese(t *testing.T) {
	deltaPlan := &plan.Plan{Phonemizer: "en-delta"}
	uDelta := plan.Unit{Role: "transition", PreutteranceMS: 100, OverlapMS: 30}
	FormatProfileFor(deltaPlan).ApplyUnitOverlap(deltaPlan, &uDelta)
	if uDelta.OverlapMS < 53.9 {
		t.Fatalf("en-delta transition overlap = %.1f, want >= 54", uDelta.OverlapMS)
	}

	vccvPlan := &plan.Plan{Phonemizer: "en-vccv"}
	uVCCV := plan.Unit{Role: "transition", PreutteranceMS: 100, OverlapMS: 30}
	FormatProfileFor(vccvPlan).ApplyUnitOverlap(vccvPlan, &uVCCV)
	if uVCCV.OverlapMS != 30 {
		t.Fatalf("en-vccv overlap changed to %.1f, want 30", uVCCV.OverlapMS)
	}

	cvPlan := &plan.Plan{
		Phonemizer: "en-cv",
		Morae: []linguistics.Mora{
			{Text: "ow", Vowel: "ow"},
			{Text: "t", Consonant: "t"},
		},
	}
	uVowel := plan.Unit{Role: "mora", Position: 0, PreutteranceMS: 100, OverlapMS: 20}
	uStop := plan.Unit{Role: "mora", Position: 1, PreutteranceMS: 100, OverlapMS: 20}
	fpCV := FormatProfileFor(cvPlan)
	fpCV.ApplyUnitOverlap(cvPlan, &uVowel)
	fpCV.ApplyUnitOverlap(cvPlan, &uStop)
	if uVowel.OverlapMS < 73.9 {
		t.Fatalf("en-cv vowel overlap = %.1f, want >= 74", uVowel.OverlapMS)
	}
	if uStop.OverlapMS != 20 {
		t.Fatalf("en-cv stop overlap = %.1f, want 20 (protected)", uStop.OverlapMS)
	}

	jaPlan := &plan.Plan{Phonemizer: "ja-kana"}
	uJA := plan.Unit{Role: "mora", PreutteranceMS: 100, OverlapMS: 20}
	FormatProfileFor(jaPlan).ApplyUnitOverlap(jaPlan, &uJA)
	if uJA.OverlapMS != 20 {
		t.Fatalf("ja-kana overlap changed to %.1f, want 20", uJA.OverlapMS)
	}
}
