package tts

import (
	"testing"

	"github.com/yh2237/UtauTTS/internal/render"
	"github.com/yh2237/UtauTTS/internal/settings"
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
	if _, err := ResolveConfig(Config{ReleaseSet: true, ReleaseMS: settings.MaxReleaseMS + 1}); err == nil {
		t.Fatal("out-of-range release was accepted")
	}
}

func TestResolveConfigNormalizesRendererAndClearsRendererOnlySettings(t *testing.T) {
	classic, err := ResolveConfig(Config{
		Language: "ja", Renderer: " CLASSIC ",
		StretchAdapt: true, StretchAdaptStrength: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if classic.Renderer != render.RendererClassic || classic.StretchAdapt {
		t.Fatalf("classic config = %#v", classic)
	}
	world, err := ResolveConfig(Config{Language: "ja", Renderer: " WORLD ", StretchAdapt: true})
	if err != nil {
		t.Fatal(err)
	}
	if world.Renderer != render.RendererWorld || !world.StretchAdapt {
		t.Fatalf("world config = %#v", world)
	}
}
