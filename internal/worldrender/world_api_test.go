package worldrender

import (
	"math"
	"testing"
)

type boundaryWorldEngine struct {
	analyzeCalls int
	synthCalls   int
	f0Calls      int
	openCalls    int
}

func (e *boundaryWorldEngine) Close() error { return nil }

func (e *boundaryWorldEngine) Analyze(samples []float64, sampleRate int, inputF0 []float64) (worldFeatures, error) {
	e.analyzeCalls++
	return worldFeatures{}, nil
}

func (e *boundaryWorldEngine) AnalyzeWith(samples []float64, sampleRate int, inputF0 []float64, frameMS, d4cThreshold float64) (worldFeatures, error) {
	e.analyzeCalls++
	return worldFeatures{}, nil
}

func (e *boundaryWorldEngine) Synthesize(features worldFeatures, sampleRate int) ([]float64, error) {
	e.synthCalls++
	length, err := worldSynthesisOutputLength(features, sampleRate)
	if err != nil {
		return nil, err
	}
	return make([]float64, length), nil
}

func (e *boundaryWorldEngine) f0(samples []float64, sampleRate int, frameMS float64) ([]float64, error) {
	e.f0Calls++
	return nil, nil
}

func (e *boundaryWorldEngine) openStream(sampleRate int, frameMS float64, fftSize, bufferSize, ringSize int) (worldStream, error) {
	e.openCalls++
	return &boundaryWorldStream{}, nil
}

type boundaryWorldStream struct{}

func (s *boundaryWorldStream) add(f0, spectrum, aperiodicity []float64) bool { return true }
func (s *boundaryWorldStream) synthesize(output []float64) bool              { return false }
func (s *boundaryWorldStream) close()                                        {}

func TestWorldValidatesOptionsBeforeCallingEngine(t *testing.T) {
	const huge = 1_000_000_000_000_000_000
	f0, spectrum, aperiodicity := []float64{200, 200}, []float64{1, 1, 1, 1}, []float64{0, 0, 0, 0}
	synthesize := func(rate int, frameMS float64) func(*World) error {
		return func(w *World) error { _, err := w.Synthesize(f0, spectrum, aperiodicity, 2, rate, frameMS); return err }
	}
	estimateF0 := func(rate int, frameMS float64) func(*World) error {
		return func(w *World) error { _, err := w.F0([]float64{0, 0}, rate, frameMS); return err }
	}
	analyze := func(rate int, frameMS, d4c float64) func(*World) error {
		return func(w *World) error { _, _, _, _, err := w.Analyze([]float64{0, 0}, rate, frameMS, d4c); return err }
	}
	openStream := func(rate int, frameMS float64, fftSize, bufferSize int) func(*World) error {
		return func(w *World) error {
			stream, err := w.OpenStream(rate, frameMS, fftSize, bufferSize)
			if stream != nil {
				stream.Close()
			}
			return err
		}
	}
	for _, test := range []struct {
		name  string
		call  func(*World) error
		valid bool
	}{
		{"synthesize zero rate", synthesize(0, 10), false},
		{"synthesize low rate", synthesize(1000, 10), false},
		{"synthesize huge rate", synthesize(huge, 10), false},
		{"synthesize NaN frame period", synthesize(16000, math.NaN()), false},
		{"synthesize huge frame period", synthesize(16000, 1e300), false},
		{"synthesize default frame period", synthesize(16000, 0), true},
		{"F0 negative rate", estimateF0(-1, 10), false},
		{"F0 low rate", estimateF0(1000, 10), false},
		{"F0 zero frame period", estimateF0(16000, 0), false},
		{"F0 tiny frame period", estimateF0(16000, math.SmallestNonzeroFloat64), false},
		{"analyze low rate", analyze(1000, 10, 0), false},
		{"analyze huge rate", analyze(huge, 10, 0), false},
		{"analyze infinite frame period", analyze(16000, math.Inf(1), 0), false},
		{"analyze NaN threshold", analyze(16000, 10, math.NaN()), false},
		{"stream low rate", openStream(1000, 10, 1024, 256), false},
		{"stream zero fft size", openStream(16000, 10, 0, 256), false},
		{"stream huge buffer size", openStream(16000, 10, 1024, huge), false},
		{"stream valid shape", openStream(16000, 10, 1024, 256), true},
	} {
		t.Run(test.name, func(t *testing.T) {
			engine := &boundaryWorldEngine{}
			err := test.call(&World{engine: engine})
			calls := engine.analyzeCalls + engine.synthCalls + engine.f0Calls + engine.openCalls
			if test.valid && (err != nil || calls != 1) {
				t.Fatalf("valid call: err=%v engine calls=%d", err, calls)
			}
			if !test.valid && (err == nil || calls != 0) {
				t.Fatalf("invalid call: err=%v engine calls=%d", err, calls)
			}
		})
	}
}

func TestValidateWorldFeaturesRejectsOutOfRangeShape(t *testing.T) {
	features := worldFeatures{Frames: 2, FFTSize: 2, F0: []float64{200, 200},
		Spectrum: []float64{1, 1, 1, 1}, Aperiodicity: []float64{0, 0, 0, 0}}
	features.FFTSize = 1_000_000_000_000_000_000
	if err := validateWorldFeatures(features); err == nil {
		t.Fatal("out-of-range FFT size was accepted")
	}
	features.FFTSize = 2
	features.Frames = 1_000_000_000_000_000_000
	if err := validateWorldFeatures(features); err == nil {
		t.Fatal("out-of-range frame count was accepted")
	}
	oneBin := worldFeatures{Frames: 2, FFTSize: 1, F0: []float64{200, 200},
		Spectrum: []float64{1, 1}, Aperiodicity: []float64{0, 0}}
	if err := validateWorldFeatures(oneBin); err == nil {
		t.Fatal("FFT size 1 was accepted")
	}
}
