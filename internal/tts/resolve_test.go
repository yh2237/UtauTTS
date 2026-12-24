package tts

import (
	"testing"

	"github.com/yh2237/UtauTTS/internal/render"
)

func TestResolveConfigReleaseDefaults(t *testing.T) {
	defaulted, err := ResolveConfig(Config{})
	if err != nil {
		t.Fatal(err)
	}
	if defaulted.ReleaseMS != render.DefaultReleaseMS || defaulted.ReleaseSet {
		t.Fatalf("default release = %v (set %v), want %v (set false)", defaulted.ReleaseMS, defaulted.ReleaseSet, render.DefaultReleaseMS)
	}
	explicitZero, err := ResolveConfig(Config{ReleaseSet: true})
	if err != nil {
		t.Fatal(err)
	}
	if explicitZero.ReleaseMS != 0 || !explicitZero.ReleaseSet {
		t.Fatalf("explicit zero release = %v (set %v), want 0 (set true)", explicitZero.ReleaseMS, explicitZero.ReleaseSet)
	}
	explicitValue, err := ResolveConfig(Config{ReleaseMS: 35})
	if err != nil {
		t.Fatal(err)
	}
	if explicitValue.ReleaseMS != 35 || explicitValue.ReleaseSet {
		t.Fatalf("explicit release = %v (set %v), want 35 (set false)", explicitValue.ReleaseMS, explicitValue.ReleaseSet)
	}
	if _, err := ResolveConfig(Config{ReleaseSet: true, ReleaseMS: MaxReleaseMS + 1}); err == nil {
		t.Fatal("out-of-range release was accepted")
	}
}

func TestResolveConfigNormalizesRendererAndClearsMethodOnlySettings(t *testing.T) {
	classic, err := ResolveConfig(Config{
		Method: "waveform-synthesis", Language: "ja", Renderer: " CLASSIC ",
		StretchAdapt: true, StretchAdaptStrength: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if classic.Renderer != render.RendererClassic || classic.StretchAdapt {
		t.Fatalf("classic config = %#v", classic)
	}
	world, err := ResolveConfig(Config{Method: "waveform-synthesis", Language: "ja", Renderer: " WORLD ", StretchAdapt: true})
	if err != nil {
		t.Fatal(err)
	}
	if world.Renderer != render.RendererWorld || !world.StretchAdapt {
		t.Fatalf("world config = %#v", world)
	}
	reference, err := ResolveConfig(Config{
		Method: "reference-matching", Language: "ja",
		PauseDurationMS: 300, PauseDurationSet: true, LeadingPreutteranceMS: 40,
	})
	if err != nil {
		t.Fatal(err)
	}
	if reference.PauseDurationMS != 0 || reference.LeadingPreutteranceMS != 0 {
		t.Fatalf("reference timing = %#v", reference)
	}
}
