package main

import (
	"math"
	"slices"

	"github.com/yh2237/gograd/autograd"
	"github.com/yh2237/gograd/tensor"
)

type maskedTarget struct {
	values, weight *autograd.Tensor
	scale          float32
}

func newMaskedTarget(values []float32, batch, window int, device tensor.Device) (*maskedTarget, error) {
	values = slices.Clone(values)
	weight, valid := make([]float32, batch*window), 0
	channels := len(values) / len(weight)
	for i := range weight {
		row := values[i*channels : (i+1)*channels]
		if math.IsNaN(float64(row[0])) {
			clear(row)
			continue
		}
		weight[i] = 1
		valid += channels
	}
	target := &maskedTarget{scale: 1 / float32(max(1, valid))}
	var err error
	if target.values, err = autograd.New(values, []int{batch, window, channels}, device, false); err != nil {
		return nil, err
	}
	if target.weight, err = autograd.New(weight, []int{batch, window, 1}, device, false); err != nil {
		target.values.Close()
		return nil, err
	}
	return target, nil
}

func (t *maskedTarget) l1(prediction *autograd.Tensor) *autograd.Tensor {
	options := autograd.LossOptions{Reduction: autograd.ReductionSum, Weight: t.weight}
	return autograd.MulScalar(autograd.L1Loss(prediction, t.values, options), t.scale)
}

func (t *maskedTarget) close() {
	t.values.Close()
	t.weight.Close()
}

func frameDeltas(values []float32, batch, window int) []float32 {
	deltas := make([]float32, 0, batch*(window-1))
	for row := range slices.Chunk(values[:batch*window], window) {
		for i := 1; i < window; i++ {
			deltas = append(deltas, row[i]-row[i-1])
		}
	}
	return deltas
}
