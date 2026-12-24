package synth

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/yh2237/UtauTTS/internal/openutau"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/plugin"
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

func TestRenditionFromResultReflectsEffectiveEnergyAndOverrideVolume(t *testing.T) {
	result := &tts.Result{
		Plan: &plan.Plan{CVVCTransitionGain: 1, Units: []plan.Unit{
			{Position: 0, Role: "mora", EnergyFactor: 0.5},
			{Position: 1, Role: "mora", ResamplerVolume: 80, ResamplerVolumeOverride: true, EnergyFactor: 0.5},
			{Position: 2, Role: "mora", ResamplerVolume: 120, ResamplerVolumeOverride: true, EnergyFactor: 1.25},
			{Position: 3, Role: "mora", EnergyFactor: 1},
		}},
		RenderReport:    &render.RenderReport{TargetF0: &render.F0Track{StartMS: 0, FrameMS: 10, Hz: []float64{440}}},
		MoraDurationsMS: []float64{100, 100, 100, 100},
		MoraPositionsMS: []float64{50, 150, 250, 350},
	}
	rendition := renditionFromResult(result)
	if rendition == nil {
		t.Fatal("rendition is nil")
	}
	for index, want := range []*float64{new(50.0), new(40.0), new(150.0), nil} {
		got := rendition.Morae[index].Volume
		if want == nil {
			if got != nil {
				t.Fatalf("mora %d volume = %v, want default", index, *got)
			}
			continue
		}
		if got == nil || math.Abs(*got-*want) > 1e-9 {
			t.Fatalf("mora %d volume = %v, want %v", index, got, *want)
		}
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

func TestCompleteProjectUsesDefaultSynthesisSettings(t *testing.T) {
	modelPath := filepath.Join(t.TempDir(), "model.json")
	modelJSON := `{
  "id":"test-model","display_name":"test-model","version":8,"feature_version":1,"mode":"intonation_frame_tcn_accent_bounded",
  "frame_pitch":{"feature_names":["vowel=a","mora_progress","frame_position","question_distance"],
    "input_weights":[[0.5,0.2,-0.3,0.4],[-0.1,0.6,0.2,-0.3]],"input_bias":[0.1,-0.2],
    "layers":[{"dilation":1,"weights":[[[0.1,0.2,-0.1],[0.2,-0.1,0.3]],[[-0.2,0.1,0.2],[0.1,0.3,-0.1]]],"bias":[0.03,-0.02]}],
    "output_weight":[70,-40],"output_bias":10,"frame_ms":10,"low_cents":-250,"high_cents":250}
}`
	if err := os.WriteFile(modelPath, []byte(modelJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	service := NewService(&plugin.Catalog{Models: []plugin.Model{{ID: "test-model", Path: modelPath}}}, "", "", nil)
	project := &openutau.UtauTTSProject{Utterances: []openutau.UtauTTSUtterance{{
		Language: "ja", Method: MethodWaveformSynthesis, ModelID: "test-model",
		MoraDurationMS: 120, PauseDurationMS: 180, Intonation: 4, ApplyPitch: true,
		AnalysisCache: openutau.UtauTTSAnalysisCache{Reading: "あ"},
	}}}
	curves := service.completeProject(context.Background(), project, []*openutau.Rendition{nil})
	request := DefaultRequest()
	request.Kana = "あ"
	request.Language = "ja"
	request.Method = MethodWaveformSynthesis
	request.ModelID = "test-model"
	request.MoraDurationMS = 120
	request.PauseDurationMS = 180
	request.IntonationStrength = 4
	request.ApplyPitch = true
	preview, err := service.PredictProsodyContext(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if preview.FramePitchCurve == nil || !reflect.DeepEqual(curves[0], openutau.FrameCurve{FrameMS: preview.FramePitchCurve.FrameMS, Cents: preview.FramePitchCurve.Cents}) {
		t.Fatalf("curve = %+v, want %+v", curves[0], preview.FramePitchCurve)
	}

	project = &openutau.UtauTTSProject{Utterances: []openutau.UtauTTSUtterance{{
		Language: "ja", Method: MethodWaveformSynthesis, ModelID: "test-model",
		MoraDurationMS: 120, PauseDurationMS: 180, Intonation: 4, ApplyPitch: false,
		AnalysisCache: openutau.UtauTTSAnalysisCache{Reading: "あ"},
	}}}
	curves = service.completeProject(context.Background(), project, []*openutau.Rendition{nil})
	if curves[0].FrameMS != 0 || len(curves[0].Cents) != 0 || len(project.Utterances[0].AnalysisCache.Morae) != 1 {
		t.Fatalf("disabled pitch curve = %+v, analysis = %+v", curves[0], project.Utterances[0].AnalysisCache)
	}
}
