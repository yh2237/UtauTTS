package prosody

import (
	"math"
	"runtime"
	"sync"
)

func flattenLayerWeights(layer SequencePitchLayer) []float64 {
	hidden := len(layer.Bias)
	weights := make([]float64, 0, hidden*hidden*3)
	for _, output := range layer.Weights {
		for _, kernels := range output[:hidden] {
			weights = append(weights, kernels[0], kernels[1], kernels[2])
		}
	}
	return weights
}

func tcnForward(state [][]float64, layers []SequencePitchLayer, sameGroup func(source, position int) bool) [][]float64 {
	return tcnForwardWithWeights(state, layers, nil, sameGroup)
}

func tcnForwardWithWeights(state [][]float64, layers []SequencePitchLayer, preflattened [][]float64, sameGroup func(source, position int) bool) [][]float64 {
	if len(state) == 0 {
		return state
	}
	if sameGroup == nil {
		if accelerated, ok := accelFrameTCNForward(state, layers); ok {
			return accelerated
		}
	}
	for layerIndex, layer := range layers {
		hidden := len(layer.Bias)
		var weights []float64
		if layerIndex < len(preflattened) && len(preflattened[layerIndex]) == hidden*hidden*3 {
			weights = preflattened[layerIndex]
		} else {
			weights = flattenLayerWeights(layer)
		}
		next := make([][]float64, len(state))
		values := make([]float64, len(state)*hidden)
		parallelPositions(len(state), func(start, end int) {
			for position := start; position < end; position++ {
				next[position] = values[position*hidden : (position+1)*hidden]
				var sources [3][]float64
				complete := true
				for kernel := range sources {
					source := position + (kernel-1)*layer.Dilation
					if source >= 0 && source < len(state) && (sameGroup == nil || sameGroup(source, position)) {
						sources[kernel] = state[source][:hidden]
					} else {
						complete = false
					}
				}
				current := state[position]
				for output := range hidden {
					value := current[output] + layer.Bias[output]
					row := weights[output*hidden*3 : (output+1)*hidden*3]
					if complete {
						left, center, right := sources[0], sources[1], sources[2]
						for input := range hidden {
							w := row[input*3 : input*3+3]
							value += w[0] * left[input]
							value += w[1] * center[input]
							value += w[2] * right[input]
						}
					} else {
						for input := range hidden {
							for kernel, source := range sources {
								if source != nil {
									value += row[input*3+kernel] * source[input]
								}
							}
						}
					}
					next[position][output] = math.Tanh(value)
				}
			}
		})
		state = next
	}
	return state
}

func parallelPositions(positions int, body func(start, end int)) {
	workers := min(runtime.GOMAXPROCS(0), max(1, positions/64))
	if workers <= 1 {
		body(0, positions)
		return
	}
	var wg sync.WaitGroup
	chunk := (positions + workers - 1) / workers
	for start := 0; start < positions; start += chunk {
		end := min(positions, start+chunk)
		wg.Go(func() { body(start, end) })
	}
	wg.Wait()
}
