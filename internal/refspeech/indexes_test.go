package refspeech

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/yh2237/UtauIDX/encoder"
	"github.com/yh2237/UtauIDX/index"
)

func testIndex(model string, frames, dims int) *index.Index {
	const apBands = 1
	return &index.Index{
		Header: index.Header{
			Version: index.Version, SampleRate: 16000, APBands: apBands, FFTSize: 512, Frames: frames,
			Channels: []index.ChannelMeta{{ID: model, Dims: dims}},
		},
		Channels:     map[string][]float32{model: make([]float32, frames*dims)},
		Spectrum:     make([]float32, frames*index.SubFrames*index.SpectrumDims),
		Aperiodicity: make([]float32, frames*index.SubFrames*apBands),
		F0:           make([]float32, frames*index.SubFrames),
		FileID:       make([]int32, frames), Position: make([]int32, frames), GlitchPenalty: make([]float32, frames),
	}
}

func writeIndex(t *testing.T, dir, name, model string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := testIndex(model, 2, 4).Save(path); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestListAndDeleteIndexes(t *testing.T) {
	dir := t.TempDir()
	path := writeIndex(t, dir, "sample.utsp", encoder.IDWavLMBasePlusL6)
	idx, err := index.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	idx.Source = filepath.Join(dir, "voice", "bank")
	idx.CacheKey = "sample"
	if err := idx.Save(path); err != nil {
		t.Fatal(err)
	}
	modified := time.UnixMilli(1712345678000)
	if err := os.Chtimes(path, modified, modified); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "broken.utsp"), []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	indexes, err := ListIndexes(dir)
	if err != nil || len(indexes) != 1 {
		t.Fatalf("indexes=%+v err=%v", indexes, err)
	}
	got := indexes[0]
	if got.Name != "sample.utsp" || got.Path != path || got.Voicebank != "bank" || got.Model != encoder.IDWavLMBasePlusL6 || got.Version != index.Version || got.SizeBytes != info.Size() || got.ModifiedMS != info.ModTime().UnixMilli() {
		t.Fatalf("unexpected index: %+v", got)
	}
	deleted, err := DeleteIndex(dir, got.Name)
	if err != nil || !deleted {
		t.Fatalf("deleted=%v err=%v", deleted, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("index remains: %v", err)
	}
	if deleted, err := DeleteIndex(dir, got.Name); err != nil || deleted {
		t.Fatalf("missing: deleted=%v err=%v", deleted, err)
	}
}

func TestDeleteIndexRejectsPaths(t *testing.T) {
	for _, name := range []string{"", "../outside.utsp", `..\outside.utsp`, "C:outside.utsp", "notes.txt", ".utsp/other.utsp"} {
		if _, err := DeleteIndex(t.TempDir(), name); err == nil {
			t.Errorf("accepted %q", name)
		}
	}
}

func TestListIndexesMissingDirectory(t *testing.T) {
	indexes, err := ListIndexes(filepath.Join(t.TempDir(), "missing"))
	if err != nil || indexes == nil || len(indexes) != 0 {
		t.Fatalf("indexes=%v err=%v", indexes, err)
	}
}
