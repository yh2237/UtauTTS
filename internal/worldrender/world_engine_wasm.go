//go:build js

package worldrender

import (
	"errors"
	"syscall/js"
	"unsafe"
)

// wasmWorldEngineはブラウザ/Node上のWORLD wasmをJSブリッジ経由で呼ぶ。
type wasmWorldEngine struct{}

func openWorldEngine(path string) (worldEngine, error) {
	_ = path
	if js.Global().Get("utauttsWorld").Type() != js.TypeObject {
		return nil, errors.New("utauttsWorld is not initialized; load the WORLD wasm module first")
	}
	return &wasmWorldEngine{}, nil
}

func (engine *wasmWorldEngine) Close() error { return nil }

func (engine *wasmWorldEngine) Analyze(samples []float64, sampleRate int, inputF0 []float64) (worldFeatures, error) {
	return engine.AnalyzeWith(samples, sampleRate, inputF0, worldFramePeriodMS, unitD4CThreshold)
}

func (engine *wasmWorldEngine) AnalyzeWith(samples []float64, sampleRate int, inputF0 []float64, frameMS, d4cThreshold float64) (worldFeatures, error) {
	api := js.Global().Get("utauttsWorld")
	if api.Get("prepareAnalyze").Type() == js.TypeFunction {
		return analyzeDirect(api, samples, sampleRate, inputF0, frameMS, d4cThreshold)
	}
	result, ok := callWorld(api, "analyze", float64SliceToJS(samples), sampleRate, float64SliceToJS(inputF0), frameMS, d4cThreshold)
	if !ok {
		return worldFeatures{}, errors.New("WORLD analyze call failed")
	}
	if !result.Get("ok").Bool() {
		return worldFeatures{}, errors.New(worldErrorMessage(result))
	}
	frames := result.Get("frames").Int()
	fftSize := result.Get("fftSize").Int()
	bins := fftSize/2 + 1
	return worldFeatures{
		Frames:        frames,
		FFTSize:       fftSize,
		FramePeriodMS: frameMS,
		F0:            float64SliceFromJS(result.Get("f0"), frames),
		Spectrum:      float64SliceFromJS(result.Get("spectrum"), frames*bins),
		Aperiodicity:  float64SliceFromJS(result.Get("aperiodicity"), frames*bins),
	}, nil
}

func analyzeDirect(api js.Value, samples []float64, sampleRate int, inputF0 []float64, frameMS, d4cThreshold float64) (worldFeatures, error) {
	prep, ok := callWorld(api, "prepareAnalyze", len(samples), sampleRate, len(inputF0), frameMS)
	if !ok {
		return worldFeatures{}, errors.New("WORLD analyze prepare failed")
	}
	if !prep.Get("ok").Bool() {
		return worldFeatures{}, errors.New(worldErrorMessage(prep))
	}
	if len(samples) > 0 {
		js.CopyBytesToJS(prep.Get("samplesBytes"), float64AsBytes(samples))
	}
	if len(inputF0) >= 2 {
		js.CopyBytesToJS(prep.Get("inputF0Bytes"), float64AsBytes(inputF0))
	}
	result, ok := callWorld(api, "execAnalyze", d4cThreshold)
	if !ok {
		return worldFeatures{}, errors.New("WORLD analyze exec failed")
	}
	if !result.Get("ok").Bool() {
		return worldFeatures{}, errors.New(worldErrorMessage(result))
	}
	frames := result.Get("frames").Int()
	fftSize := result.Get("fftSize").Int()
	bins := fftSize/2 + 1
	f0 := make([]float64, frames)
	spectrum := make([]float64, frames*bins)
	ap := make([]float64, frames*bins)
	js.CopyBytesToGo(float64AsBytes(f0), result.Get("f0Bytes"))
	js.CopyBytesToGo(float64AsBytes(spectrum), result.Get("spectrumBytes"))
	js.CopyBytesToGo(float64AsBytes(ap), result.Get("apBytes"))
	return worldFeatures{
		Frames:        frames,
		FFTSize:       fftSize,
		FramePeriodMS: frameMS,
		F0:            f0,
		Spectrum:      spectrum,
		Aperiodicity:  ap,
	}, nil
}

func (engine *wasmWorldEngine) Synthesize(features worldFeatures, sampleRate int) ([]float64, error) {
	if err := validateWorldSynthesis(features, sampleRate); err != nil {
		return nil, err
	}
	api := js.Global().Get("utauttsWorld")
	if api.Get("prepareSynthesize").Type() == js.TypeFunction {
		return synthesizeDirect(api, features, sampleRate)
	}
	result, ok := callWorld(api, "synthesize",
		float64SliceToJS(features.F0), float64SliceToJS(features.Spectrum),
		float64SliceToJS(features.Aperiodicity), features.Frames, features.FFTSize, sampleRate, features.periodMS())
	if !ok {
		return nil, errors.New("WORLD synthesize call failed")
	}
	if !result.Get("ok").Bool() {
		return nil, errors.New(worldErrorMessage(result))
	}
	samples := result.Get("samples")
	return float64SliceFromJS(samples, samples.Get("length").Int()), nil
}

func synthesizeDirect(api js.Value, features worldFeatures, sampleRate int) ([]float64, error) {
	prep, ok := callWorld(api, "prepareSynthesize", features.Frames, features.FFTSize, sampleRate, features.periodMS())
	if !ok {
		return nil, errors.New("WORLD synthesize prepare failed")
	}
	if !prep.Get("ok").Bool() {
		return nil, errors.New(worldErrorMessage(prep))
	}
	js.CopyBytesToJS(prep.Get("f0Bytes"), float64AsBytes(features.F0))
	js.CopyBytesToJS(prep.Get("spectrumBytes"), float64AsBytes(features.Spectrum))
	js.CopyBytesToJS(prep.Get("apBytes"), float64AsBytes(features.Aperiodicity))
	result, ok := callWorld(api, "execSynthesize")
	if !ok {
		return nil, errors.New("WORLD synthesize exec failed")
	}
	if !result.Get("ok").Bool() {
		return nil, errors.New(worldErrorMessage(result))
	}
	length := result.Get("length").Int()
	out := make([]float64, length)
	if length > 0 {
		js.CopyBytesToGo(float64AsBytes(out), result.Get("samplesBytes"))
	}
	return out, nil
}

func float64AsBytes(values []float64) []byte {
	if len(values) == 0 {
		return nil
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(&values[0])), len(values)*8)
}

func callWorld(api js.Value, method string, args ...any) (result js.Value, ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	jsArgs := make([]any, len(args))
	for index, arg := range args {
		jsArgs[index] = js.ValueOf(arg)
	}
	return api.Call(method, jsArgs...), true
}

func worldErrorMessage(result js.Value) string {
	message := result.Get("error").String()
	if message == "" {
		message = "WORLD failed"
	}
	return message
}

func float64SliceToJS(values []float64) js.Value {
	if len(values) == 0 {
		return js.Null()
	}
	array := js.Global().Get("Float64Array").New(len(values))
	bytes := js.Global().Get("Uint8Array").New(array.Get("buffer"), array.Get("byteOffset").Int(), len(values)*8)
	js.CopyBytesToJS(bytes, float64AsBytes(values))
	return array
}

func float64SliceFromJS(value js.Value, length int) []float64 {
	result := make([]float64, length)
	if length == 0 || value.Type() != js.TypeObject {
		return result
	}
	bytes := js.Global().Get("Uint8Array").New(value.Get("buffer"), value.Get("byteOffset").Int(), length*8)
	js.CopyBytesToGo(float64AsBytes(result), bytes)
	return result
}
