package worldrender

import (
	"fmt"
	"math"
)

// Worldは、フレーム周期とD4Cのthresholdを指定してWORLDエンジンを使う。
type World struct{ engine worldEngine }

type worldF0Analyzer interface {
	f0(samples []float64, sampleRate int, frameMS float64) ([]float64, error)
}

func OpenWorld(enginePath string) (*World, error) {
	engine, err := openWorldEngine(enginePath)
	if err != nil {
		return nil, err
	}
	return &World{engine: engine}, nil
}

func (w *World) Close() error { return w.engine.Close() }

// Analyzeはharvest・CheapTrick・D4Cの結果を返す。spectrumとaperiodicityはフレームごとにfftSize/2+1個並ぶ。
func (w *World) Analyze(samples []float64, sampleRate int, frameMS, d4cThreshold float64) (f0, spectrum, aperiodicity []float64, fftSize int, err error) {
	if err := validateWorldSampleRate(sampleRate); err != nil {
		return nil, nil, nil, 0, err
	}
	if len(samples) > maxWorldInt32 {
		return nil, nil, nil, 0, fmt.Errorf("WORLD sample count is out of range: %d", len(samples))
	}
	if math.IsNaN(frameMS) || math.IsInf(frameMS, 0) || frameMS <= 0 {
		return nil, nil, nil, 0, fmt.Errorf("WORLD frame period must be positive and finite: %v", frameMS)
	}
	if math.IsNaN(d4cThreshold) || math.IsInf(d4cThreshold, 0) {
		return nil, nil, nil, 0, fmt.Errorf("WORLD D4C threshold must be finite: %v", d4cThreshold)
	}
	analyzer, ok := w.engine.(worldAnalyzerWith)
	if !ok {
		return nil, nil, nil, 0, fmt.Errorf("WORLD analysis options are unavailable on this platform")
	}
	features, err := analyzer.AnalyzeWith(samples, sampleRate, nil, frameMS, d4cThreshold)
	if err != nil {
		return nil, nil, nil, 0, err
	}
	return features.F0, features.Spectrum, features.Aperiodicity, features.FFTSize, nil
}

func (w *World) F0(samples []float64, sampleRate int, frameMS float64) ([]float64, error) {
	if _, err := worldF0OutputLength(len(samples), sampleRate, frameMS); err != nil {
		return nil, err
	}
	analyzer, ok := w.engine.(worldF0Analyzer)
	if !ok {
		f0, _, _, _, err := w.Analyze(samples, sampleRate, frameMS, 0)
		return f0, err
	}
	return analyzer.f0(samples, sampleRate, frameMS)
}
