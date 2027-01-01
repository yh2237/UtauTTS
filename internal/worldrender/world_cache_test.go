package worldrender

import (
	"context"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func writeTestFRQ(t *testing.T, path string, hopSize, length int, f0 float64) {
	t.Helper()
	data := make([]byte, 40+length*16)
	copy(data, "FREQ0003")
	binary.LittleEndian.PutUint32(data[8:12], uint32(hopSize))
	binary.LittleEndian.PutUint32(data[36:40], uint32(length))
	for index := 0; index < length; index++ {
		binary.LittleEndian.PutUint64(data[40+index*16:48+index*16], math.Float64bits(f0))
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestFailedWorldAnalysisLeavesNoEmptyCacheEntry(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	const sampleRate = 16000
	source := filepath.Join(t.TempDir(), "unit.wav")
	if err := writePCM16(source, sampleRate, make([]float32, sampleRate/5)); err != nil {
		t.Fatal(err)
	}
	units := []Unit{
		{Source: source, LengthMS: 200, RequiredLengthMS: 200, CacheKey: "first"},
		{Source: source + ".missing", LengthMS: 200, RequiredLengthMS: 200},
	}
	cache := newWorldFeatureCache(4)
	analysis := worldAnalysis{ctx: context.Background(), engine: &fakeWorldEngine{}, inputs: []phraseInput{{SampleRate: sampleRate, Units: units}}}
	if _, err := analysis.prepare(cache); err == nil {
		t.Fatal("missing source was accepted")
	}
	if entry, found := cache.get("first"); found && entry.features.Frames == 0 {
		t.Fatal("unanalyzed unit was cached")
	}
}

func TestPrepareWorldUnitsCacheKeyIncludesFRQPath(t *testing.T) {
	const sampleRate = 16000
	dir := t.TempDir()
	source := filepath.Join(dir, "unit.wav")
	samples := make([]float32, sampleRate/5)
	for index := range samples {
		samples[index] = .1 * float32(math.Sin(2*math.Pi*200*float64(index)/float64(sampleRate)))
	}
	if err := writePCM16(source, sampleRate, samples); err != nil {
		t.Fatal(err)
	}
	frqPath := filepath.Join(dir, "unit.frq")
	writeTestFRQ(t, frqPath, 160, 21, 200)
	engine := &fakeWorldEngine{}
	input := phraseInput{SampleRate: sampleRate, Units: []Unit{
		{Source: source, OffsetMS: 0, CutoffMS: 0, LengthMS: 200, RequiredLengthMS: 200, FRQPath: frqPath},
		{Source: source, OffsetMS: 0, CutoffMS: 0, LengthMS: 200, RequiredLengthMS: 200},
	}}
	prepared, err := worldAnalysis{ctx: context.Background(), engine: engine, inputs: []phraseInput{input}}.prepare(newWorldFeatureCache(4))
	if err != nil {
		t.Fatal(err)
	}
	if engine.analyzeCalls != 2 {
		t.Fatalf("analyze calls = %d, want 2 (FRQPath must be part of the fallback cache key)", engine.analyzeCalls)
	}
	slices.Sort(engine.inputF0Lens)
	if len(engine.inputF0Lens) != 2 || engine.inputF0Lens[0] != 0 || engine.inputF0Lens[1] == 0 {
		t.Fatalf("input F0 lengths = %v, want [0 non-zero]", engine.inputF0Lens)
	}
	if len(prepared[0]) != 2 {
		t.Fatalf("prepared units = %d, want 2", len(prepared[0]))
	}
}
