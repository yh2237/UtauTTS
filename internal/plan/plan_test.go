package plan

import (
	"bytes"
	"encoding/json"
	"math"
	"testing"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/oto"
	"github.com/yh2237/UtauTTS/internal/prosody"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

func TestBuildPlacesMoraeAndPause(t *testing.T) {
	morae, err := linguistics.ParseKana("あ、んっ")
	if err != nil {
		t.Fatal(err)
	}
	bank := &voicebank.Bank{Root: "bank"}
	selections := []voicebank.Selection{
		{
			Position: 0, Mora: morae[0], Alias: "あ", Entry: oto.Entry{Filename: "a.wav"},
			Kind: voicebank.AliasCV, FallbackTier: 1,
			CandidateCount: 3, TargetScore: 100, JoinScore: -2, PathScore: 98,
		},
		{Position: 2, Mora: morae[2], Alias: "ん", Entry: oto.Entry{Filename: "n.wav"}},
		{Position: 3, Mora: morae[3], Alias: "っ", Entry: oto.Entry{Filename: "cl.wav"}},
	}
	got, err := Build(bank, "あ、んっ", morae, selections, Config{
		MoraDurationMS: 100, PauseDurationMS: 200,
		AliasPolicy: voicebank.AliasPolicyCVOnly,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Units[1].NoteStartMS != 300 || got.Units[1].DurationMS != 90 {
		t.Fatalf("nasal unit = %+v", got.Units[1])
	}
	if got.Units[2].NoteStartMS != 390 || got.Units[2].DurationMS != 100 {
		t.Fatalf("closure unit = %+v", got.Units[2])
	}
	if got.DurationMS != 490 {
		t.Fatalf("duration = %v", got.DurationMS)
	}
	if got.Version != Version || got.SelectionMode != "viterbi" || got.AliasPolicy != string(voicebank.AliasPolicyCVOnly) || got.JoinCostMode != "handcrafted" {
		t.Fatalf("plan audit = %#v", got)
	}
	if unit := got.Units[0]; unit.AliasKind != string(voicebank.AliasCV) || unit.FallbackTier != 1 || unit.CandidateCount != 3 || unit.TargetScore != 100 || unit.JoinScore != -2 || unit.PathScore != 98 {
		t.Fatalf("selection score audit = %#v", unit)
	}
	encoded, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(encoded, []byte(`"fallback_tier":0`)) {
		t.Fatalf("primary fallback tier was omitted from plan JSON: %s", encoded)
	}
}

func TestBuildMarksStandaloneCVPlan(t *testing.T) {
	morae, err := linguistics.ParseKana("\u304b\u304d")
	if err != nil {
		t.Fatal(err)
	}
	selections := []voicebank.Selection{
		{Position: 0, Mora: morae[0], Alias: "\u304b", Kind: voicebank.AliasCV, Entry: oto.Entry{Filename: "ka.wav"}},
		{Position: 1, Mora: morae[1], Alias: "\u304d", Kind: voicebank.AliasCV, Entry: oto.Entry{Filename: "ki.wav"}},
	}
	got, err := Build(&voicebank.Bank{Root: "bank"}, "\u304b\u304d", morae, selections, Config{MoraDurationMS: 140, SingleCV: true})
	if err != nil {
		t.Fatal(err)
	}
	if !got.SingleCV || got.Units[0].SpeechProfile == nil || got.Units[1].SpeechProfile == nil {
		t.Fatalf("standalone CV metadata = %+v", got)
	}
}

func TestBuildUsesPerMoraAndPauseDurationOverrides(t *testing.T) {
	morae, err := linguistics.ParseKana("あ、い")
	if err != nil {
		t.Fatal(err)
	}
	selections := []voicebank.Selection{
		{Position: 0, Mora: morae[0], Alias: "あ", Entry: oto.Entry{Filename: "a.wav"}},
		{Position: 2, Mora: morae[2], Alias: "い", Entry: oto.Entry{Filename: "i.wav"}},
	}
	got, err := Build(&voicebank.Bank{Root: "bank"}, "あ、い", morae, selections, Config{
		MoraDurationMS: 100, PauseDurationMS: 180,
		MoraDurationsMS: []float64{250, 320, 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Units) != 2 || got.Units[0].DurationMS != 250 || got.Units[1].DurationMS != 100 ||
		got.Units[1].NoteStartMS != 570 || got.DurationMS != 670 {
		t.Fatalf("overrides were not applied: units=%+v duration=%v", got.Units, got.DurationMS)
	}
}

func TestBuildAddsCVVCTransitionWithoutChangingMoraTimeline(t *testing.T) {
	morae, err := linguistics.ParseKana("あか")
	if err != nil {
		t.Fatal(err)
	}
	bank := &voicebank.Bank{Root: "bank"}
	transition := &voicebank.Selection{
		Position: 1, Mora: morae[1], Alias: "a k", Kind: voicebank.AliasVC,
		Entry: oto.Entry{Filename: "ak.wav", Preutterance: 50, Overlap: 20, Fixed: 20},
	}
	selections := []voicebank.Selection{
		{Position: 0, Mora: morae[0], Alias: "あ", Kind: voicebank.AliasCV, Entry: oto.Entry{Filename: "a.wav"}},
		{Position: 1, Mora: morae[1], Alias: "か", Kind: voicebank.AliasCV, Entry: oto.Entry{Filename: "ka.wav"}, Transition: transition},
	}
	got, err := Build(bank, "あか", morae, selections, Config{MoraDurationMS: 100, PauseDurationMS: 180})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Units) != 3 {
		t.Fatalf("units = %#v", got.Units)
	}
	if got.Units[1].Role != "transition" || got.Units[1].Alias != "a k" || got.Units[1].Position != 1 {
		t.Fatalf("transition unit = %#v", got.Units[1])
	}
	if got.Units[1].PreutteranceMS != 50 || got.Units[1].OverlapMS != 20 || got.Units[1].DurationMS != 30 {
		t.Fatalf("transition timing = %#v", got.Units[1])
	}
	if got.Units[2].Role != "mora" || got.Units[2].NoteStartMS != 100 || got.Units[2].DurationMS != 100 {
		t.Fatalf("main unit = %#v", got.Units[2])
	}
	if got.DurationMS != 200 {
		t.Fatalf("duration = %v", got.DurationMS)
	}
}

func TestBuildPlacesEnglishVCAtConsonantStart(t *testing.T) {
	morae := []linguistics.Mora{
		{Text: "dh ah", Vowel: "ah", Language: linguistics.LanguageEnglish},
		{Text: "s aa", Vowel: "aa", Language: linguistics.LanguageEnglish},
	}
	transition := &voicebank.Selection{
		Position: 1, Mora: morae[1], Alias: "@ s", Kind: voicebank.AliasVC,
		Entry: oto.Entry{Filename: "@s.wav", Preutterance: 250, Overlap: 80},
	}
	selections := []voicebank.Selection{
		{Position: 0, Mora: morae[0], Alias: "D@", Kind: voicebank.AliasCV, Entry: oto.Entry{Filename: "dh.wav"}},
		{Position: 1, Mora: morae[1], Alias: "sA", Kind: voicebank.AliasCV, Entry: oto.Entry{Filename: "sA.wav", Preutterance: 40}, Transition: transition, TransitionBeforeNote: true},
	}
	got, err := Build(&voicebank.Bank{Root: "bank"}, "", morae, selections, Config{MoraDurationMS: 120})
	if err != nil {
		t.Fatal(err)
	}
	before, vc, main := got.Units[0], got.Units[1], got.Units[2]
	if before.DurationMS != 80 || vc.NoteStartMS != 80 || vc.DurationMS != 40 || main.NoteStartMS != 120 || got.DurationMS != 240 {
		t.Fatalf("units=%#v duration=%v", got.Units, got.DurationMS)
	}
}

func TestBuildPlacesEndingInsideLastMora(t *testing.T) {
	mora := linguistics.Mora{Text: "hao", Vowel: "ao"}
	ending := &voicebank.Selection{
		Position: 0, Mora: mora, Alias: "ao R",
		Entry: oto.Entry{Filename: "ending.wav", Preutterance: 80, Overlap: 20},
	}
	selections := []voicebank.Selection{{
		Position: 0, Mora: mora, Alias: "hao", Entry: oto.Entry{Filename: "hao.wav"}, Endings: []voicebank.Selection{*ending},
	}}
	got, err := Build(&voicebank.Bank{Root: "bank"}, "hao", []linguistics.Mora{mora}, selections, Config{MoraDurationMS: 180})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Units) != 2 || got.Units[1].Role != "ending" || got.Units[1].Alias != "ao R" {
		t.Fatalf("units=%#v", got.Units)
	}
	if got.Units[1].NoteStartMS != 150 || got.Units[1].DurationMS != 30 || got.DurationMS != 180 {
		t.Fatalf("timing=%#v duration=%v", got.Units[1], got.DurationMS)
	}
}

func TestBuildAttachesProfilesForStretchAdapt(t *testing.T) {
	morae, err := linguistics.ParseKana("あ")
	if err != nil {
		t.Fatal(err)
	}
	selections := []voicebank.Selection{{
		Position: 0, Mora: morae[0], Alias: "あ",
		Entry: oto.Entry{Filename: "missing.wav"}, Kind: voicebank.AliasCV, Composite: true,
	}}
	plain, err := Build(&voicebank.Bank{Root: "bank"}, "あ", morae, selections, Config{MoraDurationMS: 100})
	if err != nil {
		t.Fatal(err)
	}
	if plain.Units[0].SpeechProfile != nil {
		t.Fatalf("profile was attached without StretchAdapt: %+v", plain.Units[0].SpeechProfile)
	}
	adapted, err := Build(&voicebank.Bank{Root: "bank"}, "あ", morae, selections, Config{MoraDurationMS: 100, StretchAdapt: true})
	if err != nil {
		t.Fatal(err)
	}
	if adapted.Units[0].SpeechProfile == nil {
		t.Fatal("StretchAdapt did not attach a speech profile")
	}
}

func TestBuildSanitizesNonFinitePredictionFactors(t *testing.T) {
	morae, err := linguistics.ParseKana("あ")
	if err != nil {
		t.Fatal(err)
	}
	selection := voicebank.Selection{Position: 0, Mora: morae[0], Alias: "あ", Entry: oto.Entry{Filename: "a.wav"}}
	got, err := Build(&voicebank.Bank{Root: "bank"}, "あ", morae, []voicebank.Selection{selection}, Config{
		Predictions: []prosody.Prediction{{PitchFactor: math.NaN(), EnergyFactor: math.Inf(1)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Units[0].PitchFactor != 1 || got.Units[0].EnergyFactor != 1 {
		t.Fatalf("non-finite prediction factors = %v/%v", got.Units[0].PitchFactor, got.Units[0].EnergyFactor)
	}
}

func TestValidatePlanDurationRejectsOutOfRangeUnits(t *testing.T) {
	p := &Plan{DurationMS: 100, Units: []Unit{{Role: "mora", NoteStartMS: -1e300, DurationMS: 1e300}}}
	if err := ValidatePlanDuration(p); err == nil {
		t.Fatal("opposite-sign out-of-range placement was accepted")
	}
	p = &Plan{DurationMS: 100, Units: []Unit{{Role: "mora", DurationMS: 100}}}
	if err := ValidatePlanDuration(p); err != nil {
		t.Fatalf("valid plan rejected: %v", err)
	}
	p.Units[0].NoteStartMS = -1
	if err := ValidatePlanDuration(p); err == nil {
		t.Fatal("negative unit start was accepted")
	}
	p.MoraTimings, p.Units[0].NoteStartMS = []prosody.MoraTiming{}, -200
	if err := ValidatePlanDuration(p); err != nil {
		t.Fatalf("consonant before the first vowel rejected: %v", err)
	}
	p.MoraTimings = nil
	p.Units[0].DurationMS = MaxPlanDurationMS + 1
	if err := ValidatePlanDuration(p); err == nil {
		t.Fatal("oversized unit duration was accepted")
	}
}

func TestBuildUsesCanonicalDurationDefaults(t *testing.T) {
	morae, err := linguistics.ParseKana("あ、")
	if err != nil {
		t.Fatal(err)
	}
	selections := []voicebank.Selection{{
		Position: 0, Mora: morae[0], Alias: "あ", Kind: voicebank.AliasCV,
		Entry: oto.Entry{Filename: "a.wav"},
	}}
	got, err := Build(&voicebank.Bank{Root: "bank"}, "あ、", morae, selections, Config{})
	if err != nil {
		t.Fatal(err)
	}
	if mora := got.Units[0]; mora.DurationMS != DefaultMoraDurationMS {
		t.Fatalf("mora duration = %v, want %v", mora.DurationMS, DefaultMoraDurationMS)
	}
	if got.DurationMS != DefaultMoraDurationMS+DefaultPauseDurationMS {
		t.Fatalf("plan duration = %v, want %v", got.DurationMS, DefaultMoraDurationMS+DefaultPauseDurationMS)
	}
}

func TestValidateMoraDurationsIncludesPauses(t *testing.T) {
	morae := []linguistics.Mora{{Text: "あ"}, {Pause: true}, {Text: "い"}}
	if err := ValidateMoraDurations(morae, []float64{120, 180, 120}); err != nil {
		t.Fatal(err)
	}
	if err := ValidateMoraDurations(morae, []float64{120, 120}); err == nil {
		t.Fatal("mora durations without a pause entry were accepted")
	}
}

func TestCVVCTransitionDurationCoversLongConsonants(t *testing.T) {
	vc := oto.Entry{Preutterance: 250, Overlap: 83}
	// 「す」の子音95msは、120msモーラの3/4まで確保する。
	if got := cvvcTransitionDuration(vc, oto.Entry{Preutterance: 152, Overlap: 57}, 120); got != 90 {
		t.Fatalf("fricative transition = %v, want 90", got)
	}
	// 「び」の子音11msは、従来の遷移長で収まる。
	if got := cvvcTransitionDuration(vc, oto.Entry{Preutterance: 19, Overlap: 8}, 120); got != 54 {
		t.Fatalf("short consonant transition = %v, want 54", got)
	}
}
