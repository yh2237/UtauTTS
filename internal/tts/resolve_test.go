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
