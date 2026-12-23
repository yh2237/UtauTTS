package acousticmodel

import (
	"fmt"
	"math"
	"runtime"
	"slices"
	"sync"

	"github.com/yh2237/UtauTTS/internal/safetensors"
	"github.com/yh2237/gograd/tensor"
)

type weights struct {
	tensors map[string]safetensors.Tensor
	err     error
}

func (w *weights) values(name string, shape ...int) []float32 {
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

type linear struct {
	inputs int
	weight *tensor.PackedB
	bias   []float32
}

func (w *weights) linear(name string, outputs, inputs int) linear {
	return linear{
		inputs: inputs,
		weight: tensor.PackB(w.values(name+".weight", outputs, inputs), outputs, inputs, true),
		bias:   w.values(name+".bias", outputs),
	}
}

func (l linear) apply(x []float32) []float32 {
	rows, width := len(x)/l.inputs, len(l.bias)
	y := make([]float32, rows*width)
	tensor.SGEMMPacked(y, x, l.weight, rows, runtime.GOMAXPROCS(0))
	parallelRows(y, width, func(_ int, row []float32) {
		for i, v := range l.bias {
			row[i] += v
		}
	})
	return y
}

type layerNorm struct{ scale, bias []float32 }

func (w *weights) layerNorm(name string, width int) layerNorm {
	return layerNorm{scale: w.values(name+".weight", width), bias: w.values(name+".bias", width)}
}

func (n layerNorm) apply(x []float32) {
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

type block struct {
	dilation        int
	kernel, bias    []float32
	norm            layerNorm
	expand, project linear
}

func (w *weights) blocks(name string, width, taps int, dilations ...int) []block {
	result := make([]block, len(dilations))
	for i, dilation := range dilations {
		prefix := fmt.Sprintf("%s.%d.", name, i)
		result[i] = block{
			dilation: dilation,
			kernel:   w.values(prefix+"conv.weight", taps, width),
			bias:     w.values(prefix+"conv.bias", width),
			norm:     w.layerNorm(prefix+"norm", width),
			expand:   w.linear(prefix+"expand", 2*width, width),
			project:  w.linear(prefix+"project", width, 2*width),
		}
	}
	return result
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
	b.norm.apply(y)
	y = b.expand.apply(y)
	parallelRows(y, 2*width, func(_ int, row []float32) {
		for i, v := range row {
			row[i] = float32(0.5 * float64(v) * (1 + math.Erf(float64(v)/math.Sqrt2)))
		}
	})
	add(x, b.project.apply(y))
}

func add(x, y []float32) {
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
