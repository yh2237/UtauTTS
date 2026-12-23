package synth

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yh2237/UtauTTS/internal/plugin"
	"github.com/yh2237/UtauTTS/internal/render"
	"github.com/yh2237/UtauTTS/internal/tts"
)

type testVoicebankResolver struct{ path string }

func TestDefaultRequestResolvesSynthesisSettings(t *testing.T) {
	service := NewService(&plugin.Catalog{}, "", "", testVoicebankResolver{path: "voicebank"})
	request := DefaultRequest()
	request.Method = tts.MethodWaveformSynthesis
	request.Language = "ja"
	request.VoicebankID = "bank"
	resolved, err := service.ResolveSynthesis(request)
	if err != nil {
		t.Fatal(err)
	}
	cfg := resolved.Config
	if cfg.MoraDurationMS != 120 || cfg.PauseDurationMS != 180 || cfg.IntonationStrength != 4 || !cfg.ApplyPitch {
		t.Fatalf("default timing/pitch = %#v", cfg)
	}
	if cfg.ContextDuration {
		t.Fatalf("default context duration = %v", cfg.ContextDuration)
	}
	for name, enabled := range map[string]bool{
		"boundary_tone": cfg.BoundaryTone, "stretch_adapt": cfg.StretchAdapt,
		"pause_context": cfg.PauseContext,
	} {
		if !enabled {
			t.Errorf("default %s = %v, want enabled", name, enabled)
		}
	}
	for name, strength := range map[string]float64{
		"context_duration": cfg.ContextDurationStrength, "boundary_tone": cfg.BoundaryToneStrength,
		"stretch_adapt": cfg.StretchAdaptStrength, "pause_context": cfg.PauseContextStrength,
	} {
		if strength != 1 {
			t.Errorf("default %s strength = %v, want 1", name, strength)
		}
	}
	if !cfg.TimingWarp || !cfg.Microprosody || len(resolved.Diagnostics) != 0 {
		t.Fatalf("timing warp = %v, microprosody = %v, diagnostics = %v", cfg.TimingWarp, cfg.Microprosody, resolved.Diagnostics)
	}
}

func (resolver testVoicebankResolver) Resolve(string) (string, bool) {
	return resolver.path, true
}

func TestBuildReferenceIndexDefaultsLanguageAndMethod(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "oto.ini"), []byte("a.wav=あ,0,0,0,0,0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	service := NewService(&plugin.Catalog{}, "", "", testVoicebankResolver{path: root})
	started, err := service.BuildReferenceIndex(Request{VoicebankID: "bank", Tone: "C4", Color: "normal"})
	if err == nil {
		t.Fatalf("expected missing reference models error, started=%v", started)
	}
	if strings.Contains(err.Error(), "method is required") || strings.Contains(err.Error(), "language is required") {
		t.Fatalf("defaults were not applied before validation: %v", err)
	}
	if !strings.Contains(err.Error(), "reference synthesis models") {
		t.Fatalf("unexpected error after config resolution: %v", err)
	}
}

func TestApplySettingsKnownIDs(t *testing.T) {
	cfg := tts.Config{MoraDurationMS: 140, ContextDuration: true, Method: tts.MethodWaveformSynthesis, Language: "ja", RenderSettings: render.RenderSettings{Renderer: "world"}}
	settings := map[string]json.RawMessage{
		"mora_duration_ms":          json.RawMessage(`130`),
		"pause_duration_ms":         json.RawMessage(`190`),
		"leading_preutterance_ms":   json.RawMessage(`45`),
		"intonation_strength":       json.RawMessage(`2.5`),
		"context_duration":          json.RawMessage(`false`),
		"context_duration_strength": json.RawMessage(`0.5`),
		"boundary_tone":             json.RawMessage(`false`),
		"boundary_tone_strength":    json.RawMessage(`0.5`),
		"stretch_adapt":             json.RawMessage(`false`),
		"stretch_adapt_strength":    json.RawMessage(`0.5`),
		"pause_context":             json.RawMessage(`false`),
		"pause_context_strength":    json.RawMessage(`0.5`),
	}
	if diagnostics := applySettingsMap(settings, &cfg); len(diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %v", diagnostics)
	}
	if cfg.MoraDurationMS != 130 || cfg.PauseDurationMS != 190 || cfg.LeadingPreutteranceMS != 45 || cfg.IntonationStrength != 2.5 {
		t.Fatalf("timing settings = %#v", cfg)
	}
	if cfg.ContextDuration || cfg.ContextDurationStrength != 0.5 {
		t.Fatalf("context duration settings = %#v", cfg)
	}
	if cfg.BoundaryTone || cfg.BoundaryToneStrength != 0.5 {
		t.Fatalf("boundary tone settings = %#v", cfg)
	}
	if cfg.StretchAdapt || cfg.StretchAdaptStrength != 0.5 {
		t.Fatalf("stretch adapt settings = %#v", cfg)
	}
	if cfg.PauseContext || cfg.PauseContextStrength != 0.5 {
		t.Fatalf("pause context settings = %#v", cfg)
	}
}

func TestApplySettingsInvalidValuesAreIgnored(t *testing.T) {
	cfg := tts.Config{MoraDurationMS: 140, ContextDuration: true, Method: tts.MethodWaveformSynthesis, Language: "ja", RenderSettings: render.RenderSettings{Renderer: "world"}}
	diagnostics := applySettingsMap(map[string]json.RawMessage{
		"mora_duration_ms": json.RawMessage(`100000000`),
		"context_duration": json.RawMessage(`"yes"`),
		"boundary_tone":    json.RawMessage(`null`),
	}, &cfg)
	if cfg.MoraDurationMS != 140 || !cfg.ContextDuration {
		t.Fatalf("invalid values changed config: %#v", cfg)
	}
	if len(diagnostics) != 3 {
		t.Fatalf("diagnostics = %v, want 3", diagnostics)
	}
}

func TestSettingsDiagnoseInapplicableTargets(t *testing.T) {
	for _, test := range []struct {
		name     string
		cfg      tts.Config
		settings map[string]json.RawMessage
		want     string
	}{
		{"method", tts.Config{Method: tts.MethodReferenceMatching, Language: "ja"},
			map[string]json.RawMessage{"timing_warp": json.RawMessage(`false`)}, "method"},
		{"renderer", tts.Config{Method: tts.MethodWaveformSynthesis, Language: "ja", RenderSettings: render.RenderSettings{Renderer: "classic"}},
			map[string]json.RawMessage{"microprosody": json.RawMessage(`false`)}, "renderer"},
		{"language", tts.Config{Method: tts.MethodWaveformSynthesis, Language: "en"},
			map[string]json.RawMessage{"boundary_tone": json.RawMessage(`false`)}, "language"},
	} {
		t.Run(test.name, func(t *testing.T) {
			diagnostics := applySettingsMap(test.settings, &test.cfg)
			if len(diagnostics) != 1 || diagnostics[0].Code != "setting-ignored" || !strings.Contains(diagnostics[0].Message, test.want) {
				t.Fatalf("diagnostics = %+v", diagnostics)
			}
		})
	}
	english := tts.Config{Method: tts.MethodWaveformSynthesis, Language: "en"}
	if diagnostics := applySettingsMap(map[string]json.RawMessage{"pause_context": json.RawMessage(`false`)}, &english); len(diagnostics) != 0 {
		t.Fatalf("English pause_context diagnostics = %+v", diagnostics)
	}
}

func TestResolveConfigClearsInapplicableSettings(t *testing.T) {
	reference, err := tts.ResolveConfig(tts.Config{
		Method: tts.MethodReferenceMatching, Language: "ja", ApplyPitch: true,
		BoundaryTone: true, StretchAdapt: true, PauseContext: true, PronunciationCorrection: true, TimingWarp: true, Microprosody: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if reference.BoundaryTone || reference.StretchAdapt || reference.PauseContext || reference.PronunciationCorrection || reference.TimingWarp || reference.Microprosody {
		t.Fatalf("reference defaults = %+v", reference)
	}
	classic, err := tts.ResolveConfig(tts.Config{Method: tts.MethodWaveformSynthesis, Language: "ja", RenderSettings: render.RenderSettings{Renderer: "classic"}, TimingWarp: true, Microprosody: true})
	if err != nil {
		t.Fatal(err)
	}
	if classic.TimingWarp || classic.Microprosody {
		t.Fatalf("classic world options = %+v", classic)
	}
	english, err := tts.ResolveConfig(tts.Config{Method: tts.MethodWaveformSynthesis, Language: "en", BoundaryTone: true, StretchAdapt: true, PauseContext: true, PronunciationCorrection: true, TimingWarp: true, Microprosody: true})
	if err != nil {
		t.Fatal(err)
	}
	if english.BoundaryTone || english.StretchAdapt || english.Microprosody || english.TimingWarp || !english.PauseContext || !english.PronunciationCorrection {
		t.Fatalf("English defaults = %+v", english)
	}
}

func TestConfigUsesExplicitModelPath(t *testing.T) {
	service := NewService(&plugin.Catalog{}, "", "", nil)
	cfg, _, err := service.config(Request{
		ModelID: "not-in-catalog", ModelPath: "out/working-model.json",
		Method: tts.MethodWaveformSynthesis, Language: "ja",
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ProsodyModelPath != "out/working-model.json" {
		t.Fatalf("explicit model path was not preserved: %#v", cfg)
	}
}

func TestEnglishPitchModelCanBeTurnedOff(t *testing.T) {
	service := NewService(plugin.DiscoverWithDefaults(nil), "", "", nil)
	for id, off := range map[string]bool{"": false, plugin.EnglishProsodyID: false, "none": true} {
		preview, err := service.PredictProsodyContext(t.Context(), Request{
			Text: "Hello world.", ModelID: id, Language: "en", Method: tts.MethodWaveformSynthesis,
			IntonationStrength: 4, ApplyPitch: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		if (preview.FramePitchCurve == nil) != off {
			t.Fatalf("model %q: pitch curve = %v", id, preview.FramePitchCurve)
		}
	}
	path := filepath.Join(t.TempDir(), "missing.safetensors")
	_, err := service.PredictProsodyContext(t.Context(), Request{
		Text: "Hello world.", ModelPath: path, Language: "en", Method: tts.MethodWaveformSynthesis, IntonationStrength: 4, ApplyPitch: true,
	})
	if err == nil || !strings.Contains(err.Error(), path) {
		t.Fatalf("explicit model was ignored: %v", err)
	}

}
