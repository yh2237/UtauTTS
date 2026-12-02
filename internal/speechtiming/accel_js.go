//go:build js

package speechtiming

import (
	"sync"
	"syscall/js"
	"unsafe"
)

type tcnHandles struct {
	mu      sync.Mutex
	mel     int
	melDone bool
	f0      int
	f0Done  bool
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

func (m *TCN) ensureMelHandle(api js.Value, inputs int) int {
	h := handlesFor(m)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.melDone {
		return h.mel
	}
	h.melDone = true
	handle := api.Call("tcnCreate",
		m.hidden, inputs, m.kernel, intsToJS(m.dilations),
		float32ToJS(m.inW.data), float32ToJS(m.inB.data),
		float32ToJS(concatTensors(m.blockW)), float32ToJS(concatTensors(m.blockB)),
		float32ToJS(concatTensors(m.normG)), float32ToJS(concatTensors(m.normB)),
		m.mels, float32ToJS(m.outW.data), float32ToJS(m.outB.data),
		0, js.Null(), js.Null(),
	).Int()
	h.mel = handle
	return handle
}

func (m *TCN) ensureF0Handle(api js.Value, inputs int) int {
	h := handlesFor(m)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.f0Done {
		return h.f0
	}
	h.f0Done = true
	out2Dim := 0
	var out2W, out2B js.Value = js.Null(), js.Null()
	if m.hasEnergy {
		out2Dim = 1
		out2W = float32ToJS(m.energyW.data)
		out2B = float32ToJS(m.energyB.data)
	}
	handle := api.Call("tcnCreate",
		m.hidden, inputs, m.f0Kernel, intsToJS(m.f0Dilations),
		float32ToJS(m.f0InW.data), float32ToJS(m.f0InB.data),
		float32ToJS(concatTensors(m.f0BlockW)), float32ToJS(concatTensors(m.f0BlockB)),
		float32ToJS(concatTensors(m.f0NormG)), float32ToJS(concatTensors(m.f0NormB)),
		1, float32ToJS(m.f0OutW.data), float32ToJS(m.f0OutB.data),
		out2Dim, out2W, out2B,
	).Int()
	h.f0 = handle
	return handle
}

func runTCNDirect(api js.Value, handle, frames, inputs, out1Dim, out2Dim int, x []float32) ([]float32, []float32, bool) {
	prep := api.Call("prepareTCNRun", handle, frames, inputs, out1Dim, out2Dim)
	if !prep.Get("ok").Bool() {
		return nil, nil, false
	}
	js.CopyBytesToJS(prep.Get("xBytes"), float32AsBytes(x))
	res := api.Call("execTCNRun")
	if !res.Get("ok").Bool() {
		return nil, nil, false
	}
	out1 := make([]float32, frames*out1Dim)
	js.CopyBytesToGo(float32AsBytes(out1), res.Get("out1Bytes"))
	var out2 []float32
	if out2Dim > 0 {
		out2 = make([]float32, frames*out2Dim)
		js.CopyBytesToGo(float32AsBytes(out2), res.Get("out2Bytes"))
	}
	return out1, out2, true
}

func (m *TCN) accelPredictMel(x []float32, frames, inputs int) ([]float32, bool) {
	api, ok := worldDspAPI()
	if !ok {
		return nil, false
	}
	handle := m.ensureMelHandle(api, inputs)
	if handle <= 0 {
		return nil, false
	}
	out, _, ok := runTCNDirect(api, handle, frames, inputs, m.mels, 0, x)
	return out, ok
}

func (m *TCN) accelPredictProsody(x []float32, frames, inputs int, wantEnergy bool) ([]float32, []float32, bool) {
	api, ok := worldDspAPI()
	if !ok {
		return nil, nil, false
	}
	handle := m.ensureF0Handle(api, inputs)
	if handle <= 0 {
		return nil, nil, false
	}
	out2Dim := 0
	if wantEnergy && m.hasEnergy {
		out2Dim = 1
	}
	return runTCNDirect(api, handle, frames, inputs, 1, out2Dim, x)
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
