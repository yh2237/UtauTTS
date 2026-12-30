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

func (engine *wasmWorldEngine) Analyze(units []worldAnalysisUnit, sampleRate int, options worldAnalysisOptions) ([]worldFeatures, error) {
	counts := make([]int32, 0, 4*len(units))
	for _, unit := range units {
		counts = append(counts, int32(len(unit.samples)), int32(len(unit.inputF0)), int32(unit.first), int32(unit.frames))
	}
	api := js.Global().Get("utauttsWorld")
	countBytes := js.Global().Get("Uint8Array").New(len(counts) * 4)
	js.CopyBytesToJS(countBytes, valueBytes(counts))
	prep, ok := callWorld(api, "prepareAnalyze", countBytes, sampleRate, options.frameMS)
	if !ok {
		return nil, errors.New("WORLD analyze prepare failed")
	}
	if !prep.Get("ok").Bool() {
		return nil, errors.New(worldErrorMessage(prep))
	}
	frames := make([]int32, len(units))
	js.CopyBytesToGo(valueBytes(frames), prep.Get("framesBytes"))
	samples, inputF0 := worldBuffer{bytes: prep.Get("samplesBytes")}, worldBuffer{bytes: prep.Get("inputF0Bytes")}
	for i, unit := range units {
		js.CopyBytesToJS(samples.next(len(unit.samples)), valueBytes(unit.samples))
		if view := inputF0.next(int(frames[i])); len(unit.inputF0) >= 2 {
			js.CopyBytesToJS(view, valueBytes(unit.inputF0))
		}
	}
	result, ok := callWorld(api, "execAnalyze", options.d4cThreshold)
	if !ok {
		return nil, errors.New("WORLD analyze exec failed")
	}
	if !result.Get("ok").Bool() {
		return nil, errors.New(worldErrorMessage(result))
	}
	f0, spectrum, aperiodicity := worldBuffer{bytes: result.Get("f0Bytes")}, worldBuffer{bytes: result.Get("spectrumBytes")}, worldBuffer{bytes: result.Get("apBytes")}
	fftSize := prep.Get("fftSize").Int()
	features := make([]worldFeatures, len(units))
	for i, unit := range units {
		features[i] = newWorldFeatures(unit, int(frames[i]), fftSize, options)
		f0.read(features[i].F0)
		spectrum.read(features[i].Spectrum)
		aperiodicity.read(features[i].Aperiodicity)
	}
	return features, nil
}

type worldBuffer struct {
	bytes js.Value
	at    int
}

func (buffer *worldBuffer) next(count int) js.Value {
	view := buffer.bytes.Call("subarray", buffer.at, buffer.at+count*8)
	buffer.at += count * 8
	return view
}

func (buffer *worldBuffer) read(values []float64) {
	js.CopyBytesToGo(valueBytes(values), buffer.next(len(values)))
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
	js.CopyBytesToJS(prep.Get("f0Bytes"), valueBytes(features.F0))
	js.CopyBytesToJS(prep.Get("spectrumBytes"), valueBytes(features.Spectrum))
	js.CopyBytesToJS(prep.Get("apBytes"), valueBytes(features.Aperiodicity))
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
		js.CopyBytesToGo(valueBytes(out), result.Get("samplesBytes"))
	}
	return out, nil
}

func valueBytes[T float64 | int32](values []T) []byte {
	if len(values) == 0 {
		return nil
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(&values[0])), len(values)*int(unsafe.Sizeof(values[0])))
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
	js.CopyBytesToJS(bytes, valueBytes(values))
	return array
}

func float64SliceFromJS(value js.Value, length int) []float64 {
	result := make([]float64, length)
	if length == 0 || value.Type() != js.TypeObject {
		return result
	}
	bytes := js.Global().Get("Uint8Array").New(value.Get("buffer"), value.Get("byteOffset").Int(), length*8)
	js.CopyBytesToGo(valueBytes(result), bytes)
	return result
}
