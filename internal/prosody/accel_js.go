//go:build js

package prosody

import (
	"sync"
	"syscall/js"
	"unsafe"
)

var (
	frameTCNHandlesMu sync.Mutex
	frameTCNHandles   = map[*SequencePitchLayer]int{}
)

func accelFrameTCNForward(state [][]float64, layers []SequencePitchLayer) ([][]float64, bool) {
	if len(state) == 0 || len(layers) == 0 {
		return nil, false
	}
	api := js.Global().Get("utauttsWorld")
	if api.Type() != js.TypeObject {
		return nil, false
	}
	hasDsp := api.Get("hasDsp")
	if hasDsp.Type() != js.TypeBoolean || !hasDsp.Bool() || api.Get("frameTCNCreate").Type() != js.TypeFunction {
		return nil, false
	}
	hidden := len(layers[0].Bias)
	if hidden <= 0 {
		return nil, false
	}
	for _, layer := range layers {
		if len(layer.Bias) != hidden {
			return nil, false
		}
	}
	key := &layers[0]
	frameTCNHandlesMu.Lock()
	handle, ok := frameTCNHandles[key]
	if !ok {
		hiddens := js.Global().Get("Int32Array").New(len(layers))
		dilations := js.Global().Get("Int32Array").New(len(layers))
		var weights []float32
		var biases []float32
		for i, layer := range layers {
			h := len(layer.Bias)
			hiddens.SetIndex(i, h)
			dilations.SetIndex(i, layer.Dilation)
			for _, output := range layer.Weights {
				for _, kernels := range output[:h] {
					weights = append(weights, float32(kernels[0]), float32(kernels[1]), float32(kernels[2]))
				}
			}
			for _, b := range layer.Bias {
				biases = append(biases, float32(b))
			}
		}
		wArr := js.Global().Get("Float32Array").New(len(weights))
		wBytes := js.Global().Get("Uint8Array").New(wArr.Get("buffer"), wArr.Get("byteOffset").Int(), len(weights)*4)
		js.CopyBytesToJS(wBytes, unsafe.Slice((*byte)(unsafe.Pointer(&weights[0])), len(weights)*4))
		bArr := js.Global().Get("Float32Array").New(len(biases))
		bBytes := js.Global().Get("Uint8Array").New(bArr.Get("buffer"), bArr.Get("byteOffset").Int(), len(biases)*4)
		js.CopyBytesToJS(bBytes, unsafe.Slice((*byte)(unsafe.Pointer(&biases[0])), len(biases)*4))
		handle = api.Call("frameTCNCreate", hiddens, dilations, wArr, bArr).Int()
		frameTCNHandles[key] = handle
	}
	frameTCNHandlesMu.Unlock()
	if handle <= 0 {
		return nil, false
	}

	frames := len(state)
	flatIn := make([]float64, frames*hidden)
	for t, row := range state {
		copy(flatIn[t*hidden:(t+1)*hidden], row[:hidden])
	}
	prep := api.Call("prepareFrameTCNRun", handle, frames, hidden)
	if !prep.Get("ok").Bool() {
		return nil, false
	}
	js.CopyBytesToJS(prep.Get("inBytes"), unsafe.Slice((*byte)(unsafe.Pointer(&flatIn[0])), len(flatIn)*8))
	res := api.Call("execFrameTCNRun")
	if !res.Get("ok").Bool() {
		return nil, false
	}
	flatOut := make([]float64, frames*hidden)
	js.CopyBytesToGo(unsafe.Slice((*byte)(unsafe.Pointer(&flatOut[0])), len(flatOut)*8), res.Get("outBytes"))
	next := make([][]float64, frames)
	for t := range next {
		next[t] = flatOut[t*hidden : (t+1)*hidden]
	}
	return next, true
}
