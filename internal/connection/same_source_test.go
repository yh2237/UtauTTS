package connection

import (
	"path/filepath"
	"runtime"
	"testing"
)

func TestSameSourceHandlesPathCaseByPlatform(t *testing.T) {
	dir := t.TempDir()
	lower := filepath.Join(dir, "voice", "a.wav")
	upper := filepath.Join(dir, "VOICE", "A.WAV")
	want := runtime.GOOS == "windows"
	if got := SameSource(lower, upper); got != want {
		t.Fatalf("SameSource case result = %v, want %v on %s", got, want, runtime.GOOS)
	}
	if !SameSource(lower, filepath.Join(dir, "voice", ".", "a.wav")) {
		t.Fatal("equivalent paths were treated as different")
	}
	if SameSource("", lower) || SameSource(lower, filepath.Join(dir, "voice", "b.wav")) {
		t.Fatal("empty or different paths were treated as the same source")
	}
}
