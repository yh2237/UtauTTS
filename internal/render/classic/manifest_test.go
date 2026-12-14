//go:build !js

package classic

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDiscoverResamplerFlagsManifestOverridesProfile(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "moresampler.exe")
	if err := os.WriteFile(exe, []byte("stub"), 0o755); err != nil {
		t.Fatal(err)
	}
	profileFlags, src := discoverResamplerFlags(exe)
	if src != "profile" || len(profileFlags) < 10 {
		t.Fatalf("expected moresampler profile, got src=%q len=%d", src, len(profileFlags))
	}

	manifest := `expressions:
  gen:
    name: Gender Factor
    abbr: gen
    type: Numerical
    min: -100
    max: 100
    default_value: 0
    is_flag: true
    flag: g
  custom:
    name: Custom Mode
    abbr: cm
    type: Options
    is_flag: true
    flag: X
    options: ["", "X1", "X2"]
  dyn:
    name: Dynamics
    abbr: dyn
    type: Curve
    is_flag: false
`
	if err := os.WriteFile(filepath.Join(dir, "moresampler.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "moreconfig.txt"), []byte("# comment\nmeta-flag-1 Mo20Mt30\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, src := discoverResamplerFlags(exe)
	if src != "manifest" {
		t.Fatalf("src = %q, want manifest", src)
	}
	// dyn(is_flag:false)は除外され、g, X, M1 の3件になる。
	if len(got) != 3 {
		t.Fatalf("got %d flags (%+v), want 3", len(got), got)
	}
	if got[0].Flag != "g" || got[0].Min != -100 || got[0].Max != 100 {
		t.Fatalf("unexpected first flag: %+v", got[0])
	}
	if got[1].Flag != "X" || got[1].Type != "options" || len(got[1].Options) != 3 {
		t.Fatalf("unexpected second flag: %+v", got[1])
	}
	if got[2].Flag != "M1" || got[2].Source != "moreconfig" {
		t.Fatalf("unexpected meta flag: %+v", got[2])
	}
}

func TestDiscoverResamplerFlagsFallbackForUnknown(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "my-custom-engine.exe")
	if err := os.WriteFile(exe, []byte("stub"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, src := discoverResamplerFlags(exe)
	if src != "fallback" || len(got) == 0 {
		t.Fatalf("expected fallback flags, got src=%q len=%d", src, len(got))
	}
}

func TestManifestFilterAndCustomAnalysisFile(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "custom.exe")
	manifest := `expression_filter: true
files: [_analysis]
expressions:
  GEN: {flag: g, type: Numerical, min: -100, max: 100, skip_output_if_default: true}
  color: {type: Options, flag: X, is_flag: false, options: ["", "X2"]}
  gen: {flag: B, type: Numerical, min: 0, max: 100}
  str: {is_flag: true, type: Options, options: ["", "e", "E"]}
`
	if err := os.WriteFile(filepath.Join(dir, "custom.yaml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	m := loadOpenUtauManifest(exe)
	descriptors, _ := discoverResamplerFlags(exe)
	if got := m.filterFlags("g-5B30EX2", descriptors); got != "g-5E" {
		t.Fatalf("resampler flags = %q", got)
	}
	m.ExpressionFilter = false
	if got := m.filterFlags("g0B30", descriptors); got != "B30" {
		t.Fatalf("default flag leaked or unfiltered flag lost: %q", got)
	}
	args := resamplerArgs{input: filepath.Join(dir, "a.wav")}
	before := newCacheKeys(m.Files).key(exe, args)
	if err := os.WriteFile(filepath.Join(dir, "a_analysis"), []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if newCacheKeys(m.Files).key(exe, args) == before {
		t.Fatal("cached audio survived a change to the declared analysis file")
	}
}
