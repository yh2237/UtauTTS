package base

import (
	"math"
	"testing"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

func TestNormalizePlanTiming(t *testing.T) {
	t.Run("onset overlap adjusts by class", func(t *testing.T) {
		if got := OnsetOverlapMS("k", 100, 60); got != 10 {
			t.Fatalf("stop overlap = %.3f, want 10", got)
		}
		if got := OnsetOverlapMS("m", 100, 10); got != 50 {
			t.Fatalf("sonorant overlap = %.3f, want 50", got)
		}
		if got := OnsetOverlapMS("s", 100, 30); got != 30 {
			t.Fatalf("fricative overlap = %.3f, want 30", got)
		}
	})
	t.Run("applies onset overlap", func(t *testing.T) {
		p := &plan.Plan{Morae: []linguistics.Mora{{Consonant: "k", Vowel: "a"}}}
		unit := plan.Unit{Role: "mora", Position: 0, AliasKind: "CV", DurationMS: 140,
			PreutteranceMS: 100, OverlapMS: 60, ConsonantMS: 120}
		if got := NormalizePlanTiming(p, unit, 20); got.OverlapMS != 10 {
			t.Fatalf("stop overlap = %.3f, want 10", got.OverlapMS)
		}
	})
}

func TestNormalizeSingleCVTimingProtectsOnsetAndVowelTail(t *testing.T) {
	p := &plan.Plan{SingleCV: true, Morae: []linguistics.Mora{{Consonant: "k", Vowel: "a"}}}
	unit := plan.Unit{
		Role: "mora", Position: 0, DurationMS: 140, PreutteranceMS: 126,
		ConsonantMS: 184, OverlapMS: 0,
		SpeechProfile: &voicebank.SpeechProfile{TrimmedLengthMS: 266, VowelTailMS: 82},
	}
	got := NormalizePlanTiming(p, unit, 20)
	if !got.CVApplied || got.PreutteranceMS >= unit.PreutteranceMS || got.ConsonantMS >= unit.ConsonantMS {
		t.Fatalf("timing was not bounded: %+v", got)
	}
	if got.PreutteranceMS > 85 || got.PreutteranceMS < 80 {
		t.Fatalf("preutterance = %.3f", got.PreutteranceMS)
	}
	if got.OverlapMS < got.PreutteranceMS-19 || math.Abs(got.PreutteranceMS-got.OverlapMS-18) > 1 {
		t.Fatalf("onset fade was not shortened: %+v", got)
	}
	minimumTail := math.Max(SingleCVMinimumVowelTailMS, unit.DurationMS*SingleCVVowelTailRatio)
	if got.PreutteranceMS+unit.DurationMS+20-got.ConsonantMS < minimumTail-1e-9 {
		t.Fatalf("vowel tail was not preserved: %+v", got)
	}
}

func TestNormalizeVCVTimingKeepsValidOTOAnchors(t *testing.T) {
	unit := plan.Unit{
		Role: "mora", AliasKind: "VCV", DurationMS: 140,
		PreutteranceMS: 210, OverlapMS: 70, ConsonantMS: 360,
		SpeechProfile: &voicebank.SpeechProfile{
			Applied: true, TrimmedLengthMS: 560, StableStartMS: 335,
		},
	}
	got := NormalizePlanTiming(&plan.Plan{}, unit, 20)
	if got.PreutteranceMS != 210 || got.ConsonantMS != 360 || got.OverlapMS != 70 || got.Scale != 1 {
		t.Fatalf("valid VCV anchors changed: %+v", got)
	}
	if got.CVApplied {
		t.Fatalf("valid VCV was reported as corrected: %+v", got)
	}
}

func TestNormalizeVCVTimingRepairsBrokenBoundaries(t *testing.T) {
	cases := []plan.Unit{
		{Role: "mora", AliasKind: "VCV", DurationMS: 140, PreutteranceMS: 210, OverlapMS: 260, ConsonantMS: 360},
		{Role: "mora", AliasKind: "VCV", DurationMS: 140, PreutteranceMS: 210, OverlapMS: 70, ConsonantMS: 120},
		{Role: "mora", AliasKind: "VCV", DurationMS: 140, PreutteranceMS: -10, OverlapMS: 0, ConsonantMS: 360},
		{Role: "mora", AliasKind: "VCV", DurationMS: 140, PreutteranceMS: 620, OverlapMS: 70, ConsonantMS: 700,
			SpeechProfile: &voicebank.SpeechProfile{Applied: true, TrimmedLengthMS: 560}},
	}
	for _, unit := range cases {
		got := NormalizePlanTiming(&plan.Plan{}, unit, 20)
		if !got.CVApplied {
			t.Fatalf("broken VCV was not corrected: %+v", unit)
		}
		if got.OverlapMS > got.PreutteranceMS || got.ConsonantMS < got.PreutteranceMS {
			t.Fatalf("broken VCV was not repaired: %+v", got)
		}
	}
}

func TestRenderPhraseKeepsValidVCVAnchors(t *testing.T) {
	p := &plan.Plan{Units: []plan.Unit{{Role: "mora", AliasKind: "VCV", DurationMS: 140,
		PreutteranceMS: 210, OverlapMS: 70, ConsonantMS: 360}}}
	phone := preparePhrase(p, Config{ReleaseMS: 20}, classicTiming{}).Phones[0]
	if phone.Placement.Preutter != 210 || phone.Timing.ConsonantMS != 360 {
		t.Fatalf("VCV timing = %+v", phone)
	}
	if p.Units[0].PreutteranceMS != 210 || p.Units[0].ConsonantMS != 360 {
		t.Fatalf("source plan was mutated: %+v", p.Units[0])
	}
}

func TestSingleCVWorldOverlap(t *testing.T) {
	t.Run("keeps onset fade controlled", func(t *testing.T) {
		p := &plan.Plan{SingleCV: true, Morae: []linguistics.Mora{{Consonant: "k", Vowel: "a"}}}
		unit := plan.Unit{Position: 0, PreutteranceMS: 126, OverlapMS: 80}
		if got := SingleCVOverlapMS(p, unit, 84); got != 18 {
			t.Fatalf("world overlap = %.3f, want 18", got)
		}
		unit.OverlapMS = 0
		if got := SingleCVOverlapMS(p, unit, 84); got != 0 {
			t.Fatalf("zero overlap changed to %.3f", got)
		}
	})
	t.Run("adds vowel boundary blend", func(t *testing.T) {
		p := &plan.Plan{SingleCV: true, Morae: []linguistics.Mora{
			{Vowel: "a"}, {Vowel: "a"}, {Vowel: "i"}, {Consonant: "k", Vowel: "a"},
		}}
		if got := SingleCVOverlapMS(p, plan.Unit{Position: 1}, 0); got != SingleCVSameVowelOverlapMS {
			t.Fatalf("same-vowel overlap = %.3f, want %.3f", got, SingleCVSameVowelOverlapMS)
		}
		if got := SingleCVOverlapMS(p, plan.Unit{Position: 2}, 0); got != SingleCVDefaultVowelOverlapMS {
			t.Fatalf("vowel overlap = %.3f, want %.3f", got, SingleCVDefaultVowelOverlapMS)
		}
		if got := SingleCVOverlapMS(p, plan.Unit{Position: 3}, 0); got != 0 {
			t.Fatalf("consonant onset overlap = %.3f, want 0", got)
		}
	})
}

func TestNormalizeLongVCVCompressesAndKeepsVowelTail(t *testing.T) {
	unit := plan.Unit{Role: "mora", AliasKind: "VCV", DurationMS: 140, PreutteranceMS: 360, OverlapMS: 120, ConsonantMS: 439}
	got := NormalizeTiming(unit, 20)
	if math.Abs(got.PreutteranceMS-105) > 0.001 {
		t.Fatalf("preutterance = %.3f, want 105", got.PreutteranceMS)
	}
	if math.Abs(got.OverlapMS-35) > 0.001 {
		t.Fatalf("overlap = %.3f, want 35", got.OverlapMS)
	}
	if got.ConsonantMS >= got.PreutteranceMS+unit.DurationMS+20-(20+49) {
		t.Fatalf("consonant %.3f leaves no guaranteed vowel tail", got.ConsonantMS)
	}
}

func TestSpeechSourceOnsetUsesReliableNearbyLandmark(t *testing.T) {
	unit := plan.Unit{PreutteranceMS: 60, SpeechProfile: &voicebank.SpeechProfile{VoicingStartMS: 68, VoicingConfidence: .9, TransitionConfidence: .8}}
	if got := unit.SpeechProfile.OnsetMS(unit.PreutteranceMS); got != 68 {
		t.Fatalf("source onset=%v", got)
	}
	unit.SpeechProfile.VoicingStartMS = 100
	if got := unit.SpeechProfile.OnsetMS(unit.PreutteranceMS); got != 60 {
		t.Fatalf("distant source onset=%v", got)
	}
	unit.SpeechProfile.VoicingStartMS = 65
	unit.SpeechProfile.TransitionConfidence = .2
	if got := unit.SpeechProfile.OnsetMS(unit.PreutteranceMS); got != 60 {
		t.Fatalf("uncertain source onset=%v", got)
	}
}

func legatoPlan() *plan.Plan {
	return &plan.Plan{
		Language: "ja", SingleCV: true,
		Morae: []linguistics.Mora{
			{Text: "よ", Consonant: "y", Vowel: "o"}, {Text: "い", Vowel: "i"}, {Text: "、", Pause: true}, {Text: "い", Vowel: "i"}, {Text: "か", Consonant: "k", Vowel: "a"},
		},
	}
}

func TestSingleCVLegatoOnlyForVowelAfterVoicedMora(t *testing.T) {
	synthesisPlan := legatoPlan()
	cases := []struct {
		name string
		unit plan.Unit
		want bool
	}{
		{"vowel after voiced mora", plan.Unit{Role: "mora", Position: 1, AliasKind: "CV"}, true},
		{"vowel after pause", plan.Unit{Role: "mora", Position: 3, AliasKind: "CV"}, false},
		{"consonant mora", plan.Unit{Role: "mora", Position: 4, AliasKind: "CV"}, false},
		{"recorded vowel transition", plan.Unit{Role: "mora", Position: 1, AliasKind: "VCV"}, false},
		{"silent unit", plan.Unit{Role: "mora", Position: 1, AliasKind: "CV", Silent: true}, false},
	}
	for _, c := range cases {
		synthesisPlan.Units = []plan.Unit{c.unit}
		proc := make(worldTiming, len(synthesisPlan.Units))
		preparePhrase(synthesisPlan, Config{}, proc)
		if got := proc[0].Legato; got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
	synthesisPlan.SingleCV = false
	synthesisPlan.Units = []plan.Unit{cases[0].unit}
	proc := make(worldTiming, len(synthesisPlan.Units))
	preparePhrase(synthesisPlan, Config{}, proc)
	if proc[0].Legato {
		t.Error("continuous-voicebank plan used the single-CV legato join")
	}
}
