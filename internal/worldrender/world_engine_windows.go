//go:build windows

package worldrender

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"syscall"
	"unsafe"
)

type windowsWorldEngine struct {
	dll                                            *syscall.DLL
	shape, analyze, analyzeD4C, synthesize, f0Proc *syscall.Proc
}

type windowsWorldShape struct {
	SampleCount, SampleRate int32
	FramePeriodMS           float64
	FrameCount, FFTSize     int32
}

type windowsWorldAnalysis struct {
	Samples                 uintptr
	SampleCount, SampleRate int32
	FramePeriodMS           float64
	InputF0                 uintptr
	InputF0Count            int32
	F0, Spectrum, AP        uintptr
}

type windowsWorldSynthesis struct {
	F0         uintptr
	FrameCount int32
	Spectrum   uintptr
	AP         uintptr
	FFTSize    int32
	FrameMS    float64
	SampleRate int32
	Output     uintptr
	OutputSize int32
}

func windowsSlicePointer[T any](values []T) uintptr {
	if len(values) == 0 {
		return 0
	}
	return uintptr(unsafe.Pointer(&values[0]))
}

func openWorldEngine(path string) (worldEngine, error) {
	dll, err := syscall.LoadDLL(path)
	if err != nil {
		return nil, fmt.Errorf("load UtauTTS WORLD engine: %w", err)
	}
	find := func(name string) (*syscall.Proc, error) {
		proc, findErr := dll.FindProc(name)
		if findErr != nil {
			return nil, fmt.Errorf("WORLD engine export %s: %w", name, findErr)
		}
		return proc, nil
	}
	shape, err := find("UtauTTSWorldAnalysisShape")
	if err != nil {
		_ = dll.Release()
		return nil, err
	}
	analyze, err := find("UtauTTSWorldAnalyze")
	if err != nil {
		_ = dll.Release()
		return nil, err
	}
	synthesize, err := find("UtauTTSWorldSynthesize")
	if err != nil {
		_ = dll.Release()
		return nil, err
	}
	analyzeD4C, _ := dll.FindProc("UtauTTSWorldAnalyzeD4C")
	f0Proc, _ := dll.FindProc("UtauTTSWorldF0")
	return &windowsWorldEngine{dll: dll, shape: shape, analyze: analyze, analyzeD4C: analyzeD4C, synthesize: synthesize, f0Proc: f0Proc}, nil
}

func (engine *windowsWorldEngine) Close() error {
	return engine.dll.Release()
}

func worldError(buffer []byte) string {
	for index, value := range buffer {
		if value == 0 {
			return string(buffer[:index])
		}
	}
	return string(buffer)
}

func (engine *windowsWorldEngine) Analyze(samples []float64, sampleRate int, inputF0 []float64) (worldFeatures, error) {
	return engine.AnalyzeWith(samples, sampleRate, inputF0, worldFramePeriodMS, unitD4CThreshold)
}

func (engine *windowsWorldEngine) AnalyzeWith(samples []float64, sampleRate int, inputF0 []float64, frameMS, d4cThreshold float64) (worldFeatures, error) {
	if err := validateWorldSampleRate(sampleRate); err != nil {
		return worldFeatures{}, err
	}
	if d4cThreshold != 0 && engine.analyzeD4C == nil {
		return worldFeatures{}, fmt.Errorf("WORLD engine export UtauTTSWorldAnalyzeD4C is missing")
	}
	errorBuffer := make([]byte, 512)
	shape := windowsWorldShape{SampleCount: int32(len(samples)), SampleRate: int32(sampleRate), FramePeriodMS: frameMS}
	ok, _, _ := engine.shape.Call(uintptr(unsafe.Pointer(&shape)), windowsSlicePointer(errorBuffer), uintptr(len(errorBuffer)))
	if ok == 0 {
		return worldFeatures{}, fmt.Errorf("WORLD analysis shape: %s", worldError(errorBuffer))
	}
	frames := int(shape.FrameCount)
	if len(inputF0) >= 2 {
		frames = len(inputF0)
	}
	features := worldFeatures{Frames: frames, FFTSize: int(shape.FFTSize), FramePeriodMS: frameMS}
	bins := features.FFTSize/2 + 1
	features.F0 = make([]float64, features.Frames)
	features.Spectrum = make([]float64, features.Frames*bins)
	features.Aperiodicity = make([]float64, features.Frames*bins)
	request := windowsWorldAnalysis{
		Samples: windowsSlicePointer(samples), SampleCount: int32(len(samples)), SampleRate: int32(sampleRate), FramePeriodMS: frameMS,
		InputF0: windowsSlicePointer(inputF0), InputF0Count: int32(len(inputF0)),
		F0: windowsSlicePointer(features.F0), Spectrum: windowsSlicePointer(features.Spectrum), AP: windowsSlicePointer(features.Aperiodicity),
	}
	if d4cThreshold != 0 {
		ok, _, _ = engine.analyzeD4C.Call(uintptr(unsafe.Pointer(&request)), uintptr(math.Float64bits(d4cThreshold)), windowsSlicePointer(errorBuffer), uintptr(len(errorBuffer)))
	} else {
		ok, _, _ = engine.analyze.Call(uintptr(unsafe.Pointer(&request)), windowsSlicePointer(errorBuffer), uintptr(len(errorBuffer)))
	}
	runtime.KeepAlive(samples)
	runtime.KeepAlive(inputF0)
	runtime.KeepAlive(features)
	if ok == 0 {
		return worldFeatures{}, fmt.Errorf("WORLD analysis: %s", worldError(errorBuffer))
	}
	return features, nil
}

func (engine *windowsWorldEngine) f0(samples []float64, sampleRate int, frameMS float64) ([]float64, error) {
	if engine.f0Proc == nil {
		return nil, errors.New("WORLD engine export UtauTTSWorldF0 is missing")
	}
	length, err := worldF0OutputLength(len(samples), sampleRate, frameMS)
	if err != nil {
		return nil, err
	}
	errorBuffer := make([]byte, 512)
	output := make([]float64, length)
	count, _, _ := engine.f0Proc.Call(windowsSlicePointer(samples), uintptr(len(samples)), uintptr(sampleRate),
		uintptr(math.Float64bits(frameMS)), windowsSlicePointer(output), uintptr(len(output)),
		windowsSlicePointer(errorBuffer), uintptr(len(errorBuffer)))
	runtime.KeepAlive(samples)
	runtime.KeepAlive(output)
	if int32(count) <= 0 {
		return nil, fmt.Errorf("WORLD F0: %s", worldError(errorBuffer))
	}
	if int(count) > len(output) {
		return nil, fmt.Errorf("WORLD F0 returned too many frames: %d > %d", count, len(output))
	}
	return output[:int(count)], nil
}

func (engine *windowsWorldEngine) Synthesize(features worldFeatures, sampleRate int) ([]float64, error) {
	length, err := worldSynthesisOutputLength(features, sampleRate)
	if err != nil {
		return nil, err
	}
	output := make([]float64, length)
	errorBuffer := make([]byte, 512)
	request := windowsWorldSynthesis{
		F0: windowsSlicePointer(features.F0), FrameCount: int32(features.Frames), Spectrum: windowsSlicePointer(features.Spectrum), AP: windowsSlicePointer(features.Aperiodicity),
		FFTSize: int32(features.FFTSize), FrameMS: features.periodMS(), SampleRate: int32(sampleRate), Output: windowsSlicePointer(output), OutputSize: int32(len(output)),
	}
	ok, _, _ := engine.synthesize.Call(uintptr(unsafe.Pointer(&request)), windowsSlicePointer(errorBuffer), uintptr(len(errorBuffer)))
	runtime.KeepAlive(features)
	runtime.KeepAlive(output)
	if ok == 0 {
		return nil, fmt.Errorf("WORLD synthesis: %s", worldError(errorBuffer))
	}
	return output, nil
}
