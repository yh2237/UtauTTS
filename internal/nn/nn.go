package nn

import (
	"fmt"
	"math"
	"runtime"
	"slices"
	"sync"

	"github.com/yh2237/UtauTTS/internal/safetensors"
	"github.com/yh2237/gograd/tensor"
)

type Weights struct {
	tensors map[string]safetensors.Tensor
	err     error
}

func NewWeights(tensors map[string]safetensors.Tensor) *Weights { return &Weights{tensors: tensors} }

func (w *Weights) Err() error { return w.err }

func (w *Weights) Values(name string, shape ...int) []float32 {
	value := w.tensors[name]
	if slices.Equal(value.Shape, shape) {
		return value.Data
	}
	if w.err == nil {
		w.err = fmt.Errorf("%s shape %v, want %v", name, value.Shape, shape)
	}
	count := 1
	for _, size := range shape {
		count *= size
	}
	return make([]float32, count)
}

type Linear struct {
	inputs int
	weight []float32
	packed func() *tensor.PackedB
	bias   []float32
}

func (w *Weights) Linear(name string, outputs, inputs int) Linear {
	weight := w.Values(name+".weight", outputs, inputs)
	return Linear{
		inputs: inputs,
		weight: weight,
		packed: sync.OnceValue(func() *tensor.PackedB { return tensor.PackB(weight, outputs, inputs, true) }),
		bias:   w.Values(name+".bias", outputs),
	}
}

func (l Linear) Apply(x []float32) []float32 {
	rows, width := len(x)/l.inputs, len(l.bias)
	y := make([]float32, rows*width)
	tensor.SGEMMPacked(y, x, l.packed(), rows, runtime.GOMAXPROCS(0))
	parallelRows(y, width, func(_ int, row []float32) {
		for i, v := range l.bias {
			row[i] += v
		}
	})
	return y
}

type LayerNorm struct{ scale, bias []float32 }

func (w *Weights) LayerNorm(name string, width int) LayerNorm {
	return LayerNorm{scale: w.Values(name+".weight", width), bias: w.Values(name+".bias", width)}
}

func (n LayerNorm) Apply(x []float32) {
	parallelRows(x, len(n.bias), func(_ int, row []float32) {
		mean, variance := 0.0, 0.0
		for _, v := range row {
			mean += float64(v)
		}
		mean /= float64(len(row))
		for _, v := range row {
			variance += (float64(v) - mean) * (float64(v) - mean)
		}
		scale := 1 / math.Sqrt(variance/float64(len(row))+1e-5)
		for i, v := range row {
			row[i] = float32((float64(v)-mean)*scale)*n.scale[i] + n.bias[i]
		}
	})
}

type Blocks struct {
	layers []block
	accelerator
}

type block struct {
	dilation        int
	kernel, bias    []float32
	norm            LayerNorm
	expand, project Linear
}

func (w *Weights) Blocks(name string, width, taps int, dilations ...int) *Blocks {
	result := &Blocks{layers: make([]block, len(dilations))}
	for i, dilation := range dilations {
		prefix := fmt.Sprintf("%s.%d.", name, i)
		result.layers[i] = block{
			dilation: dilation,
			kernel:   w.Values(prefix+"conv.weight", taps, width),
			bias:     w.Values(prefix+"conv.bias", width),
			norm:     w.LayerNorm(prefix+"norm", width),
			expand:   w.Linear(prefix+"expand", 2*width, width),
			project:  w.Linear(prefix+"project", width, 2*width),
		}
	}
	return result
}

func (b *Blocks) Apply(x []float32) {
	if b.accelerate(b.layers, x) {
		return
	}
	for _, layer := range b.layers {
		layer.apply(x)
	}
}

func (b block) apply(x []float32) {
	width := len(b.bias)
	frames, taps := len(x)/width, len(b.kernel)/width
	y := make([]float32, len(x))
	parallelRows(y, width, func(frame int, row []float32) {
		copy(row, b.bias)
		for tap := range taps {
			source := frame + (tap-taps/2)*b.dilation
			if source < 0 || source >= frames {
				continue
			}
			input, kernel := x[source*width:][:len(row)], b.kernel[tap*width:][:len(row)]
			for i := range row {
				row[i] += input[i] * kernel[i]
			}
		}
	})
	b.norm.Apply(y)
	y = b.expand.Apply(y)
	parallelRows(y, 2*width, func(_ int, row []float32) {
		for i, v := range row {
			row[i] = float32(0.5 * float64(v) * (1 + math.Erf(float64(v)/math.Sqrt2)))
		}
	})
	Add(x, b.project.Apply(y))
}

const SpanFeatures = 9

func SpanPosition(startMS, endMS, atMS float64) [SpanFeatures]float32 {
	length, after, before := max(1, endMS-startMS), atMS-startMS, endMS-atMS
	near := func(ms float64) float64 { return min(max(0, ms), 200) / 100 }
	var result [SpanFeatures]float32
	for i, v := range [SpanFeatures]float64{
		after / length, near(after), near(before), math.Log(length / 80),
		math.Exp(-after / 20), math.Exp(-before / 20), math.Exp(-after / 60), math.Exp(-before / 60), 1,
	} {
		result[i] = float32(v)
	}
	return result
}

func Add(x, y []float32) {
	for i, v := range y {
		x[i] += v
	}
}

func parallelRows(x []float32, width int, work func(index int, row []float32)) {
	rows := len(x) / width
	workers := min(runtime.GOMAXPROCS(0), max(1, rows/16))
	var group sync.WaitGroup
	for worker := range workers {
		run := func() {
			for i := worker * rows / workers; i < (worker+1)*rows/workers; i++ {
				work(i, x[i*width:(i+1)*width])
			}
		}
		if worker == workers-1 {
			run()
		} else {
			group.Go(run)
		}
	}
	group.Wait()
}
