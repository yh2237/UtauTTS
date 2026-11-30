package refspeech

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/yh2237/UtauIDX/encoder"
)

func TestCleanupTrimsOldIndexes(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 27; i++ {
		path := writeIndex(t, dir, fmt.Sprintf("index-%02d.utsp", i), encoder.IDWavLMBasePlusL6)
		stamp := time.Now().Add(time.Duration(i-30) * time.Hour)
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	result, err := Cleanup(dir)
	if err != nil {
		t.Fatal(err)
	}
	remaining, err := filepath.Glob(filepath.Join(dir, "*.utsp"))
	if err != nil {
		t.Fatal(err)
	}
	if result.Indexes != 3 || len(remaining) != 24 {
		t.Fatalf("result=%+v remaining=%d", result, len(remaining))
	}
}
