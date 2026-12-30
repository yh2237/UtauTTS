//go:build js

package nn

import (
	"sync"
	"syscall/js"
	"unsafe"
)

type accelerator struct {
	once   sync.Once
	handle int
}

func (a *accelerator) accelerate(layers []block, x []float32) bool {
	api := js.Global().Get("utauttsWorld")
	if api.Type() != js.TypeObject || !api.Get("hasDsp").Truthy() || len(x) == 0 {
		return false
	}
	a.once.Do(func() { a.handle = createBlocks(api, layers) })
	if a.handle <= 0 {
		return false
	}
	js.CopyBytesToJS(api.Call("prepareBlocksRun", len(x)), float32Bytes(x))
	result := api.Call("execBlocksRun", a.handle, len(x)/len(layers[0].bias), len(x))
	if result.IsNull() {
		return false
	}
	js.CopyBytesToGo(float32Bytes(x), result)
	return true
}

func createBlocks(api js.Value, layers []block) int {
	var weights []float32
	dilations := make([]any, len(layers))
	for i, layer := range layers {
		dilations[i] = layer.dilation
		for _, values := range [][]float32{
			layer.kernel, layer.bias, layer.norm.scale, layer.norm.bias,
			layer.expand.weight, layer.expand.bias, layer.project.weight, layer.project.bias,
		} {
			weights = append(weights, values...)
		}
	}
	array := js.Global().Get("Uint8Array").New(len(weights) * 4)
	js.CopyBytesToJS(array, float32Bytes(weights))
	width := len(layers[0].bias)
	return api.Call("blocksCreate", width, len(layers[0].kernel)/width, dilations, array).Int()
}

func float32Bytes(values []float32) []byte {
	return unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(values))), len(values)*4)
}
