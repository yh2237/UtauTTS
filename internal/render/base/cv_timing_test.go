package base

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/voicebank"
	"github.com/yh2237/UtauTTS/internal/wavfile"
	"github.com/yh2237/audiodsp/wav"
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

func TestShortLeadingPreutteranceKeepsWorldPlacement(t *testing.T) {
	source := filepath.Join(t.TempDir(), "a.wav")
	if err := wavfile.Write(source, &wav.PCM{SampleRate: 16000, Channels: 1, Data: make([]int16, 8000)}); err != nil {
		t.Fatal(err)
	}
	prepare := func(leadingMS float64) *WorldPhrase {
		p := &plan.Plan{DurationMS: 280, Units: []plan.Unit{
			{Role: "mora", AliasKind: "VCV", Source: source, DurationMS: 140, PreutteranceMS: 120, OverlapMS: 40, ConsonantMS: 180},
			{Role: "mora", AliasKind: "VCV", Source: source, Position: 1, NoteStartMS: 140, DurationMS: 140, PreutteranceMS: 120, OverlapMS: 40, ConsonantMS: 180},
		}}
		phrase, err := prepareWorld(p, Config{ReleaseMS: 20, LeadingPreutteranceMS: leadingMS}, MeasureWorldPitches)
		if err != nil {
			t.Fatal(err)
		}
		return phrase
	}
	full, short := prepare(0), prepare(40)
	if short.LeadingMS != 40 || short.Phones[0].PositionMS >= 0 {
		t.Fatalf("leading %.1f, first position %.1f", short.LeadingMS, short.Phones[0].PositionMS)
	}
	for i := range full.Phones {
		wantShift, shift := full.LeadingMS-short.LeadingMS, full.Phones[i].PositionMS-short.Phones[i].PositionMS
		if math.Abs(shift-wantShift) > 1e-9 || short.Processing[i].SkipMS != full.Processing[i].SkipMS {
			t.Errorf("phone %d moved %.1fms (want %.1f), skip %.1f (want %.1f)", i, shift, wantShift,
				short.Processing[i].SkipMS, full.Processing[i].SkipMS)
		}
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

func TestClassicShortCVPreservesFricative(t *testing.T) {
	p := &plan.Plan{
		SingleCV: true,
		Morae:    []linguistics.Mora{{Vowel: "a"}, {Consonant: "sh", Vowel: "i"}},
		Units: []plan.Unit{
			{Role: "mora", Alias: "あ", DurationMS: 60, PreutteranceMS: 10},
			{Role: "mora", Position: 1, Alias: "し", NoteStartMS: 60, DurationMS: 60, PreutteranceMS: 121.081, ConsonantMS: 145, OverlapMS: 52},
		},
	}
	phones := preparePhrase(p, Config{}, classicTiming{}).Phones
	if phones[1].Placement.Preutter < 60 || phones[1].PositionMS < phones[0].NoteStartMS+phones[0].Placement.Preutter {
		t.Fatalf("し starts outside the available interval: %+v", phones[1])
	}
	if end := phones[0].Envelope[4].XMS; end < 30 {
		t.Fatalf("あ ends at %.2f ms", end)
	}
}

func TestClassicMixedBankOnsets(t *testing.T) {
	p := &plan.Plan{Morae: []linguistics.Mora{{Consonant: "k"}, {Consonant: "sh"}, {Consonant: "k"}}, Units: []plan.Unit{
		{Role: "mora", AliasKind: "VCV", Alias: "a か", DurationMS: 120},
		{Role: "mora", Position: 1, AliasKind: "CV", Alias: "し", NoteStartMS: 120, DurationMS: 120, PreutteranceMS: 120, OverlapMS: 50},
		{Role: "transition", Position: 2, AliasKind: "VC", Alias: "i k", NoteStartMS: 240, DurationMS: 30},
		{Role: "mora", Position: 2, AliasKind: "CV", Alias: "か", NoteStartMS: 240, DurationMS: 120},
	}}
	phrase := prepareClassic(p, Config{})
	for i, phone := range phrase.Processing {
		if phone.HasOnset != (i == 1) {
			t.Errorf("%s: automatic consonant velocity = %v", p.Units[i].Alias, phone.HasOnset)
		}
	}
	if fade := phrase.Phones[0].Envelope[3].XMS; fade < 40 {
		t.Fatalf("previous vowel fades at %.2f ms", fade)
	}
	if pre := phrase.Phones[1].Placement.Preutter; pre < 75 {
		t.Fatalf("fricative compressed to %.2f ms", pre)
	}
	pre := 100.0
	if err := plan.ApplyUnitOverrides(p.Units, []plan.UnitOverride{{Index: 1, PreutteranceMS: &pre}}); err != nil {
		t.Fatal(err)
	}
	if got := prepareClassic(p, Config{}).Phones[1].Placement.Preutter; got != pre {
		t.Fatalf("manual preutterance changed to %.2f ms", got)
	}

}
