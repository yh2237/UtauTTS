//go:build js

package speechtiming

import (
	"sync"
	"syscall/js"
	"unsafe"
)

type tcnHandles struct {
	mu     sync.Mutex
	f0     int
	f0Done bool
}

var modelHandles sync.Map // map[*TCN]*tcnHandles

func handlesFor(m *TCN) *tcnHandles {
	if v, ok := modelHandles.Load(m); ok {
		return v.(*tcnHandles)
	}
	h := &tcnHandles{}
	actual, _ := modelHandles.LoadOrStore(m, h)
	return actual.(*tcnHandles)
}

func worldDspAPI() (js.Value, bool) {
	api := js.Global().Get("utauttsWorld")
	if api.Type() != js.TypeObject {
		return js.Undefined(), false
	}
	hasDsp := api.Get("hasDsp")
	if hasDsp.Type() != js.TypeBoolean || !hasDsp.Bool() {
		return js.Undefined(), false
	}
	return api, true
}

func float32ToJS(values []float32) js.Value {
	if len(values) == 0 {
		return js.Null()
	}
	arr := js.Global().Get("Float32Array").New(len(values))
	bytes := js.Global().Get("Uint8Array").New(arr.Get("buffer"), arr.Get("byteOffset").Int(), len(values)*4)
	js.CopyBytesToJS(bytes, float32AsBytes(values))
	return arr
}

func float32AsBytes(values []float32) []byte {
	if len(values) == 0 {
		return nil
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(&values[0])), len(values)*4)
}

func float64AsBytes(values []float64) []byte {
	if len(values) == 0 {
		return nil
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(&values[0])), len(values)*8)
}

func concatTensors(list []tensor) []float32 {
	total := 0
	for _, t := range list {
		total += len(t.data)
	}
	out := make([]float32, 0, total)
	for _, t := range list {
		out = append(out, t.data...)
	}
	return out
}

func intsToJS(values []int) js.Value {
	arr := js.Global().Get("Int32Array").New(len(values))
	for i, v := range values {
		arr.SetIndex(i, v)
	}
	return arr
}

func (m *TCN) ensureF0Handle(api js.Value, inputs int) int {
	h := handlesFor(m)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.f0Done {
		return h.f0
	}
	h.f0Done = true
	handle := api.Call("tcnCreate",
		m.hidden, inputs, m.f0Kernel, intsToJS(m.f0Dilations),
		float32ToJS(m.f0InW.data), float32ToJS(m.f0InB.data),
		float32ToJS(concatTensors(m.f0BlockW)), float32ToJS(concatTensors(m.f0BlockB)),
		float32ToJS(concatTensors(m.f0NormG)), float32ToJS(concatTensors(m.f0NormB)),
		1, float32ToJS(m.f0OutW.data), float32ToJS(m.f0OutB.data),
	).Int()
	h.f0 = handle
	return handle
}

func (m *TCN) accelPredictF0(x []float32, frames, inputs int) ([]float32, bool) {
	api, ok := worldDspAPI()
	if !ok {
		return nil, false
	}
	handle := m.ensureF0Handle(api, inputs)
	if handle <= 0 {
		return nil, false
	}
	prep := api.Call("prepareTCNRun", handle, frames, inputs, 1)
	if !prep.Get("ok").Bool() {
		return nil, false
	}
	js.CopyBytesToJS(prep.Get("xBytes"), float32AsBytes(x))
	res := api.Call("execTCNRun")
	if !res.Get("ok").Bool() {
		return nil, false
	}
	out := make([]float32, frames)
	js.CopyBytesToGo(float32AsBytes(out), res.Get("outBytes"))
	return out, true
}

func accelResample(inSpec, inAp, positions []float64, frames, bins int) ([]float64, []float64, bool) {
	api, ok := worldDspAPI()
	if !ok {
		return nil, nil, false
	}
	prep := api.Call("prepareResample", frames, bins)
	if !prep.Get("ok").Bool() {
		return nil, nil, false
	}
	js.CopyBytesToJS(prep.Get("inSpecBytes"), float64AsBytes(inSpec))
	js.CopyBytesToJS(prep.Get("inApBytes"), float64AsBytes(inAp))
	js.CopyBytesToJS(prep.Get("posBytes"), float64AsBytes(positions))
	res := api.Call("execResample")
	if !res.Get("ok").Bool() {
		return nil, nil, false
	}
	outSpec := make([]float64, frames*bins)
	outAp := make([]float64, frames*bins)
	js.CopyBytesToGo(float64AsBytes(outSpec), res.Get("outSpecBytes"))
	js.CopyBytesToGo(float64AsBytes(outAp), res.Get("outApBytes"))
	return outSpec, outAp, true
}
