//go:build !js

package classic

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func cacheWAVCount(t *testing.T, dir string) int {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, entry := range entries {
		if !entry.IsDir() && strings.EqualFold(filepath.Ext(entry.Name()), ".wav") {
			count++
		}
	}
	return count
}

func TestPruneSkipsWhileCacheIsPinned(t *testing.T) {
	savedWrites := cacheWritesSincePrune
	t.Cleanup(func() { cacheWritesSincePrune = savedWrites })

	cacheDir := t.TempDir()
	total := maxCachedResamplerFiles + 8
	for i := 0; i < total; i++ {
		path := filepath.Join(cacheDir, fmt.Sprintf("%04d.wav", i))
		if err := os.WriteFile(path, []byte("wav"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	unpin := pinCachedFile(filepath.Join(cacheDir, "0000.wav"))
	cacheWritesSincePrune = 31
	maybePruneResamplerCache(cacheDir)
	if got := cacheWAVCount(t, cacheDir); got != total {
		t.Fatalf("prune removed files while cache was pinned: %d of %d remain", got, total)
	}
	unpin()
	cacheWritesSincePrune = 31
	maybePruneResamplerCache(cacheDir)
	if got := cacheWAVCount(t, cacheDir); got > pruneTargetFiles {
		t.Fatalf("prune left %d files, want at most %d", got, pruneTargetFiles)
	}
}
