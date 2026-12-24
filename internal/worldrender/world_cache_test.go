package worldrender

import (
	"context"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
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
	prepared, err := prepareWorldUnits(context.Background(), engine, input, newWorldFeatureCache(4), 1)
	if err != nil {
		t.Fatal(err)
	}
	if engine.analyzeCalls != 2 {
		t.Fatalf("analyze calls = %d, want 2 (FRQPath must be part of the fallback cache key)", engine.analyzeCalls)
	}
	if len(engine.inputF0Lens) != 2 || engine.inputF0Lens[0] == 0 || engine.inputF0Lens[1] != 0 {
		t.Fatalf("input F0 lengths = %v, want [non-zero 0]", engine.inputF0Lens)
	}
	if len(prepared) != 2 {
		t.Fatalf("prepared units = %d, want 2", len(prepared))
	}
}

func TestPrepareWorldUnitsCacheKeyIncludesSampleRate(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "unit.wav")
	samples := make([]float32, 16000/5)
	if err := writePCM16(source, 16000, samples); err != nil {
		t.Fatal(err)
	}
	engine := &fakeWorldEngine{}
	cache := newWorldFeatureCache(4)
	unit := Unit{Source: source, LengthMS: 200, RequiredLengthMS: 200}

	if _, err := prepareWorldUnits(context.Background(), engine, phraseInput{SampleRate: 16000, Units: []Unit{unit}}, cache, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := prepareWorldUnits(context.Background(), engine, phraseInput{SampleRate: 48000, Units: []Unit{unit}}, cache, 1); err == nil {
		t.Fatal("mismatched sample rate hit 16kHz cache instead of failing")
	}
}
