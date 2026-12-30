package worldrender

import (
	"context"
	"errors"
	"math"
	"path/filepath"
	"sync"
	"testing"
)

type fakeWorldEngine struct {
	mu           sync.Mutex
	analyzeCalls int
	synthCalls   int
	inputF0Lens  []int
}

func (e *fakeWorldEngine) Close() error { return nil }

func (e *fakeWorldEngine) Analyze(units []worldAnalysisUnit, rate int, options worldAnalysisOptions) ([]worldFeatures, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	results := make([]worldFeatures, len(units))
	for i, unit := range units {
		e.analyzeCalls++
		e.inputF0Lens = append(e.inputF0Lens, len(unit.inputF0))
		hop := int(math.Round(worldFramePeriodMS * float64(rate) / 1000))
		features := newWorldFeatures(unit, len(unit.samples)/hop+1, 16, options)
		for frame := range features.F0 {
			features.F0[frame] = 200
		}
		for index := range features.Spectrum {
			features.Spectrum[index] = 1
		}
		for index := range features.Aperiodicity {
			features.Aperiodicity[index] = .1
		}
		results[i] = features
	}
	return results, nil
}

func (e *fakeWorldEngine) Synthesize(features worldFeatures, rate int) ([]float64, error) {
	e.synthCalls++
	length, err := worldSynthesisOutputLength(features, rate)
	if err != nil {
		return nil, err
	}
	return make([]float64, length), nil
}

func TestWorldPhraseReturnsSpeechResults(t *testing.T) {
	const rate = 16000
	path := filepath.Join(t.TempDir(), "unit.wav")
	samples := make([]float32, rate)
	for index := range samples {
		samples[index] = .1 * float32(math.Sin(2*math.Pi*200*float64(index)/rate))
	}
	if err := writePCM16(path, rate, samples); err != nil {
		t.Fatal(err)
	}
	engine := &fakeWorldEngine{}
	input := phraseInput{
		SampleRate: rate,
		F0Curve:    []float64{200, 200, 200, 200, 200, 200, 200, 200},
		Units: []Unit{{
			Source: path, PositionMS: 0, LengthMS: 80, RequiredLengthMS: 80,
			Volume: 100, VolumeSet: true, Speech: &SpeechTiming{UnitIndex: 0},
		}},
	}
	_, results, err := renderUtauTTSWorldPhrase(context.Background(), engine, input, newWorldFeatureCache(4))
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].UnitIndex != 0 {
		t.Fatalf("speech results = %+v", results)
	}
}

func TestWorldPhrasePipelineRejectsShortPhrase(t *testing.T) {
	if _, _, err := renderUtauTTSWorldPhrase(context.Background(), &fakeWorldEngine{}, phraseInput{F0Curve: []float64{200}}, nil); err == nil {
		t.Fatal("short phrase was accepted")
	}
}

func TestWorldPhrasePipelineStopsWhenCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	engine := &fakeWorldEngine{}
	input := phraseInput{
		SampleRate: 16000,
		F0Curve:    []float64{200, 200},
		Units:      []Unit{{Source: filepath.Join(t.TempDir(), "missing.wav"), LengthMS: 20}},
	}
	if _, _, err := renderUtauTTSWorldPhrase(ctx, engine, input, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if engine.analyzeCalls != 0 || engine.synthCalls != 0 {
		t.Fatalf("canceled render still ran WORLD: analyze=%d synth=%d", engine.analyzeCalls, engine.synthCalls)
	}
}

func TestWorldPhrasePipelineRejectsTooLowSampleRate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "low.wav")
	if err := writePCM16(path, 1, []float32{0, .1, -.1, 0}); err != nil {
		t.Fatal(err)
	}
	engine := &fakeWorldEngine{}
	input := phraseInput{
		SampleRate: 1,
		F0Curve:    []float64{200, 200, 200, 200},
		Units: []Unit{{
			Source: path, PositionMS: 0, LengthMS: 40, RequiredLengthMS: 40,
			Volume: 100, VolumeSet: true,
		}},
	}
	if _, _, err := renderUtauTTSWorldPhrase(context.Background(), engine, input, newWorldFeatureCache(4)); err == nil {
		t.Fatal("1 Hz unit was accepted")
	}
	if engine.analyzeCalls != 0 {
		t.Fatalf("analyze calls = %d, want 0", engine.analyzeCalls)
	}
}
