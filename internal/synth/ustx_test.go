package synth

import (
	"math"
	"testing"

	"github.com/yh2237/UtauTTS/internal/oto"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/render"
	"github.com/yh2237/UtauTTS/internal/tts"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

func TestRenditionFromResultUsesTargetF0AndUnitAdjustments(t *testing.T) {
	position := 1
	preutterance, overlap := 100.0, 20.0
	result := &tts.Result{
		Voicebank: &voicebank.Bank{Entries: map[string][]oto.Entry{
			"a き": {{Alias: "a き", Preutterance: 70, Overlap: 10, OtoPath: "other.ini", Line: 2}, {Alias: "a き", Preutterance: 80, Overlap: 30, OtoPath: "oto.ini", Line: 2}},
		}},
		Plan: &plan.Plan{Language: "ja", Units: []plan.Unit{
			{Position: 0, Role: "mora", Alias: "- か", OtoPath: "oto.ini", OtoLine: 1, ResamplerVolume: 70, ResamplerVolumeOverride: true},
			{Position: 1, Role: "mora", Alias: "a き", OtoPath: "oto.ini", OtoLine: 2},
			{Position: 1, Role: "ending", Alias: "i R", OtoPath: "oto.ini", OtoLine: 3, ResamplerVolume: 50, ResamplerVolumeOverride: true},
		}},
		RenderReport:    &render.RenderReport{TargetF0: &render.F0Track{StartMS: -50, FrameMS: 10, Hz: []float64{440, 0, 880}}},
		MoraDurationsMS: []float64{100, 120},
		MoraPositionsMS: []float64{50, 160},
	}
	rendition := renditionFromResult(result, []plan.UnitOverride{{Position: &position, Role: "mora", PreutteranceMS: &preutterance, OverlapMS: &overlap}})
	if rendition == nil {
		t.Fatal("rendition is nil")
	}
	if rendition.Phonemizer != openUtauVCVPhonemizer {
		t.Fatalf("phonemizer = %q", rendition.Phonemizer)
	}
	if rendition.Pitch.StartMS != -50 || rendition.Pitch.FrameMS != 10 {
		t.Fatalf("pitch timing = %+v", rendition.Pitch)
	}
	for index, want := range []float64{6900, 6900, 8100} {
		if math.Abs(rendition.Pitch.Cents[index]-want) > 1e-9 {
			t.Fatalf("pitch = %v, want A4, A4 (unvoiced frame held), A5", rendition.Pitch.Cents)
		}
	}
	first, second := rendition.Morae[0], rendition.Morae[1]
	if first.StartMS != 0 || first.DurationMS != 100 || first.Volume == nil || *first.Volume != 70 || first.PreutterDelta != nil {
		t.Fatalf("first mora = %+v", first)
	}
	if second.StartMS != 100 || second.DurationMS != 120 || second.Volume != nil ||
		second.PreutterDelta == nil || *second.PreutterDelta != 20 || second.OverlapDelta == nil || *second.OverlapDelta != -10 {
		t.Fatalf("second mora = %+v", second)
	}

	result.RenderReport.TargetF0 = nil
	if renditionFromResult(result, nil) != nil {
		t.Fatal("a result without the target F0 must fall back to the project pitch")
	}
}

func TestUSTXPhonemizerFollowsPlanAliases(t *testing.T) {
	for _, tc := range []struct {
		name  string
		plan  plan.Plan
		bank  *voicebank.Bank
		wants string
	}{
		{"continuous sounds", plan.Plan{Language: "ja", Units: []plan.Unit{{Role: "mora", Alias: "- あ"}, {Role: "mora", Alias: "a い"}}}, nil, openUtauVCVPhonemizer},
		{"CVVC", plan.Plan{Language: "ja", Units: []plan.Unit{{Role: "mora", Alias: "か"}, {Role: "transition", Alias: "a k"}, {Role: "mora", Alias: "か"}}}, nil, openUtauCVVCPhonemizer},
		{"single sounds", plan.Plan{Language: "ja", Units: []plan.Unit{{Role: "mora", Alias: "か"}}}, nil, ""},
		{"voicebank default", plan.Plan{Language: "ja", Units: []plan.Unit{{Role: "mora", Alias: "か"}}},
			&voicebank.Bank{DefaultPhonemizer: "OpenUtau.Plugin.Builtin.JapanesePresampPhonemizer"}, "OpenUtau.Plugin.Builtin.JapanesePresampPhonemizer"},
		{"other language", plan.Plan{Language: "en", Units: []plan.Unit{{Role: "mora", Alias: "a い"}}}, nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ustxPhonemizer(&tc.plan, tc.bank); got != tc.wants {
				t.Fatalf("phonemizer = %q, want %q", got, tc.wants)
			}
		})
	}
}

func TestProjectFromPlanCarriesPlanTiming(t *testing.T) {
	p := &plan.Plan{
		Version: 1,
		Reading: "カキ",
		Units: []plan.Unit{
			{Position: 0, Mora: "カ", NoteStartMS: 0, DurationMS: 100, PitchFactor: 1},
			{Position: 1, Role: "transition", NoteStartMS: 55, DurationMS: 40, PitchFactor: 1},
			{Position: 1, Mora: "キ", NoteStartMS: 130, DurationMS: 120, PitchFactor: 1},
		},
	}
	cfg := tts.Config{Text: "カキ", MoraDurationMS: 140, PauseDurationMS: 180}

	project := projectFromPlan(cfg, p, "bank")
	utterance := project.Utterances[0]
	if len(utterance.AnalysisCache.Morae) != 2 {
		t.Fatalf("morae = %d, want 2", len(utterance.AnalysisCache.Morae))
	}
	wantDurations := []float64{100, 120}
	for index, want := range wantDurations {
		if got := utterance.AutomaticMoraDurMS[index]; got != want {
			t.Fatalf("AutomaticMoraDurMS[%d] = %v, want %v", index, got, want)
		}
	}
	wantPositions := []float64{0, 130}
	for index, want := range wantPositions {
		if got := utterance.AutomaticMoraPosMS[index]; got != want {
			t.Fatalf("AutomaticMoraPosMS[%d] = %v, want %v", index, got, want)
		}
	}
}
