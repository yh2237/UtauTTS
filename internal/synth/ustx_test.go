package synth

import (
	"math"
	"testing"

	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/render"
	"github.com/yh2237/UtauTTS/internal/tts"
)

func TestRenditionFromResultUsesTargetF0AndUnitAdjustments(t *testing.T) {
	result := &tts.Result{
		Plan: &plan.Plan{Language: "ja", Units: []plan.Unit{
			{Position: 0, Role: "mora", Alias: "- か", Color: "Soft", OtoPath: "oto.ini", OtoLine: 1, ResamplerVolume: 70, ResamplerVolumeOverride: true},
			{Position: 1, Role: "mora", Alias: "a き", OtoPath: "oto.ini", OtoLine: 2},
			{Position: 1, Role: "ending", Alias: "i R", OtoPath: "oto.ini", OtoLine: 3, ResamplerVolume: 50, ResamplerVolumeOverride: true},
		}},
		RenderReport:    &render.RenderReport{TargetF0: &render.F0Track{StartMS: -50, FrameMS: 10, Hz: []float64{440, 0, 880}}},
		MoraDurationsMS: []float64{100, 120},
		MoraPositionsMS: []float64{50, 160},
	}
	rendition := renditionFromResult(result)
	if rendition == nil {
		t.Fatal("rendition is nil")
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
	if first.StartMS != 0 || first.DurationMS != 100 || first.Volume == nil || *first.Volume != 70 {
		t.Fatalf("first mora = %+v", first)
	}
	if second.StartMS != 100 || second.DurationMS != 120 || second.Volume != nil {
		t.Fatalf("second mora = %+v", second)
	}

	result.RenderReport.TargetF0 = nil
	if renditionFromResult(result) != nil {
		t.Fatal("a result without the target F0 must fall back to the project pitch")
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

	project := projectFromPlan(cfg, p)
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
