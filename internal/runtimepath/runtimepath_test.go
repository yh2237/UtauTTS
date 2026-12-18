package runtimepath

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestFindUsesRuntimeDirectory(t *testing.T) {
	dir := t.TempDir()
	name := "utautts-test-engine.so"
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("test"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("UTAUTTS_RUNTIME_DIR", dir)
	found, err := Find("", name, false)
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	if found != path {
		t.Fatalf("Find = %q, want %q", found, path)
	}
}

func TestFindRejectsMissingExplicitPath(t *testing.T) {
	t.Setenv("UTAUTTS_RUNTIME_DIR", "")
	if _, err := Find(filepath.Join(t.TempDir(), "missing.so"), "missing.so", false); err == nil {
		t.Fatal("Find accepted a missing explicit path")
	}
}

func TestLibraryName(t *testing.T) {
	want := "utautts-world-engine.so"
	switch runtime.GOOS {
	case "windows":
		want = "utautts-world-engine.dll"
	case "darwin":
		want = "utautts-world-engine.dylib"
	}
	if got := LibraryName("utautts-world-engine"); got != want {
		t.Fatalf("LibraryName = %q, want %q", got, want)
	}
}
