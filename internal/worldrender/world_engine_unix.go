//go:build (linux || darwin) && cgo

package worldrender

/*
#cgo linux LDFLAGS: -ldl
#include <dlfcn.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>

typedef struct { int sample_count; int sample_rate; double frame_period_ms; int frame_count; int fft_size; } WorldShape;
typedef struct { const double* samples; const double* input_f0; double* f0; double* spectrum; double* ap; int sample_count; int input_f0_count; int first_frame; int spectrum_frames; } WorldUnit;
typedef struct { const double* f0; int frame_count; const double* spectrum; const double* ap; int fft_size; double frame_period_ms; int sample_rate; double* output; int output_count; } WorldSynthesis;
typedef int (*WorldShapeFn)(WorldShape*, char*, int);
typedef int (*WorldAnalyzeFn)(const WorldUnit*, int, int, double, double, char*, int);
typedef int (*WorldSynthesizeFn)(const WorldSynthesis*, char*, int);
typedef struct { void* handle; WorldShapeFn shape; WorldAnalyzeFn analyze; WorldSynthesizeFn synthesize; } WorldEngine;

static WorldEngine* world_open(const char* path, char* error, int capacity) {
  WorldEngine* engine = (WorldEngine*)calloc(1, sizeof(WorldEngine));
  if (!engine) return NULL;
  engine->handle = dlopen(path, RTLD_NOW | RTLD_LOCAL);
  if (!engine->handle) { snprintf(error, capacity, "%s", dlerror()); free(engine); return NULL; }
#define LOAD(field, name) do { engine->field = (void*)dlsym(engine->handle, name); if (!engine->field) { snprintf(error, capacity, "missing %s", name); dlclose(engine->handle); free(engine); return NULL; } } while (0)
  LOAD(shape, "UtauTTSWorldAnalysisShape");
  LOAD(analyze, "UtauTTSWorldAnalyzeUnits");
  LOAD(synthesize, "UtauTTSWorldSynthesize");
#undef LOAD
  return engine;
}
static void world_close(WorldEngine* engine) { if (engine) { dlclose(engine->handle); free(engine); } }
static int world_shape(WorldEngine* engine, WorldShape* request, char* error, int capacity) { return engine->shape(request, error, capacity); }
static int world_analyze(WorldEngine* engine, const WorldUnit* unit, int sample_rate, double frame_period_ms, double d4c_threshold, char* error, int capacity) { return engine->analyze(unit, 1, sample_rate, frame_period_ms, d4c_threshold, error, capacity); }
static int world_synthesize(WorldEngine* engine, const WorldSynthesis* request, char* error, int capacity) { return engine->synthesize(request, error, capacity); }
*/
import "C"

import (
	"fmt"
	"unsafe"
)

type unixWorldEngine struct{ pointer *C.WorldEngine }

func openWorldEngine(path string) (worldEngine, error) {
	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cPath))
	errorBuffer := make([]byte, 512)
	pointer := C.world_open(cPath, (*C.char)(unsafe.Pointer(&errorBuffer[0])), C.int(len(errorBuffer)))
	if pointer == nil {
		return nil, fmt.Errorf("load UtauTTS WORLD engine: %s", cString(errorBuffer))
	}
	return &unixWorldEngine{pointer: pointer}, nil
}

func (engine *unixWorldEngine) Close() error {
	C.world_close(engine.pointer)
	engine.pointer = nil
	return nil
}

func (engine *unixWorldEngine) Analyze(units []worldAnalysisUnit, sampleRate int, options worldAnalysisOptions) ([]worldFeatures, error) {
	if err := validateWorldSampleRate(sampleRate); err != nil {
		return nil, err
	}
	features := make([]worldFeatures, len(units))
	for i, unit := range units {
		var err error
		if features[i], err = engine.analyzeUnit(unit, sampleRate, options); err != nil {
			return nil, err
		}
	}
	return features, nil
}

func (engine *unixWorldEngine) analyzeUnit(unit worldAnalysisUnit, sampleRate int, options worldAnalysisOptions) (worldFeatures, error) {
	errorBuffer := make([]byte, 512)
	shape := C.WorldShape{sample_count: C.int(len(unit.samples)), sample_rate: C.int(sampleRate), frame_period_ms: C.double(options.frameMS)}
	if C.world_shape(engine.pointer, &shape, (*C.char)(unsafe.Pointer(&errorBuffer[0])), C.int(len(errorBuffer))) == 0 {
		return worldFeatures{}, fmt.Errorf("WORLD analysis shape: %s", cString(errorBuffer))
	}
	features := newWorldFeatures(unit, int(shape.frame_count), int(shape.fft_size), options)
	cSamples, cInputF0, cF0 := cBytes(unit.samples), cBytes(unit.inputF0), cBytes(features.F0)
	cSpectrum, cAP := cBytes(features.Spectrum), cBytes(features.Aperiodicity)
	defer freePointers([]unsafe.Pointer{cSamples, cInputF0, cF0, cSpectrum, cAP})
	request := C.WorldUnit{
		samples: (*C.double)(cSamples), sample_count: C.int(len(unit.samples)),
		input_f0: (*C.double)(cInputF0), input_f0_count: C.int(len(unit.inputF0)),
		f0: (*C.double)(cF0), spectrum: (*C.double)(cSpectrum), ap: (*C.double)(cAP),
		first_frame: C.int(unit.first), spectrum_frames: C.int(features.spectrumFrames()),
	}
	if C.world_analyze(engine.pointer, &request, C.int(sampleRate), C.double(options.frameMS), C.double(options.d4cThreshold), (*C.char)(unsafe.Pointer(&errorBuffer[0])), C.int(len(errorBuffer))) == 0 {
		return worldFeatures{}, fmt.Errorf("WORLD analysis: %s", cString(errorBuffer))
	}
	copy(features.F0, unsafe.Slice((*float64)(cF0), len(features.F0)))
	copy(features.Spectrum, unsafe.Slice((*float64)(cSpectrum), len(features.Spectrum)))
	copy(features.Aperiodicity, unsafe.Slice((*float64)(cAP), len(features.Aperiodicity)))
	return features, nil
}

func (engine *unixWorldEngine) Synthesize(features worldFeatures, sampleRate int) ([]float64, error) {
	length, err := worldSynthesisOutputLength(features, sampleRate)
	if err != nil {
		return nil, err
	}
	output := make([]float64, length)
	errorBuffer := make([]byte, 512)
	cF0, cSpectrum := cBytes(features.F0), cBytes(features.Spectrum)
	cAP, cOutput := cBytes(features.Aperiodicity), cBytes(output)
	defer freePointers([]unsafe.Pointer{cF0, cSpectrum, cAP, cOutput})
	request := C.WorldSynthesis{
		f0: (*C.double)(cF0), frame_count: C.int(features.Frames), spectrum: (*C.double)(cSpectrum), ap: (*C.double)(cAP),
		fft_size: C.int(features.FFTSize), frame_period_ms: C.double(features.periodMS()), sample_rate: C.int(sampleRate), output: (*C.double)(cOutput), output_count: C.int(len(output)),
	}
	if C.world_synthesize(engine.pointer, &request, (*C.char)(unsafe.Pointer(&errorBuffer[0])), C.int(len(errorBuffer))) == 0 {
		return nil, fmt.Errorf("WORLD synthesis: %s", cString(errorBuffer))
	}
	copy(output, unsafe.Slice((*float64)(cOutput), len(output)))
	return output, nil
}
