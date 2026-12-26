package synth

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRemoveRetiredCachesKeepsCurrentCache(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"reference-index/bank", "english-reference", "voice-adaptation"} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(path, "file"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := removeRetiredCaches(dir); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "voice-adaptation" {
		t.Fatalf("remaining caches = %v, want only voice-adaptation", entries)
	}
}
