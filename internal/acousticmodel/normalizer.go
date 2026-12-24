package acousticmodel

import (
	"github.com/yh2237/UtauTTS/internal/nn"
	"github.com/yh2237/UtauTTS/internal/spectralenvelope"
)

const (
	normalizerWidth  = 160
	normalizerOrders = 29
	normalizerInputs = normalizerOrders + 3
)

type normalizer struct {
	cepstrum []float32
	input    nn.Linear
	blocks   []nn.Block
	norm     nn.LayerNorm
	output   nn.Linear
}

func loadNormalizer(w *nn.Weights) normalizer {
	return normalizer{
		cepstrum: w.Values("normalizer.cepstrum.weight", normalizerOrders, spectralenvelope.Bands),
		input:    w.Linear("normalizer.input", normalizerWidth, normalizerInputs),
		blocks:   w.Blocks("normalizer.blocks", normalizerWidth, 7, 1, 1, 2, 2, 1),
		norm:     w.LayerNorm("normalizer.norm", normalizerWidth),
		output:   w.Linear("normalizer.output", modelOrders, normalizerWidth),
	}
}

func (n normalizer) normalize(track spectralenvelope.Track, levelsDB []float64) []float64 {
	coefficients := make([]float64, len(levelsDB)*normalizerOrders)
	mean, total := make([]float64, normalizerOrders), 0.0
	for frame, level := range levelsDB {
		row, weight := track.Row(frame), clamp((level+35)/10, 0, 1)
		total += weight
		for order := range normalizerOrders {
			sum := 0.0
			for band, v := range n.cepstrum[order*spectralenvelope.Bands : (order+1)*spectralenvelope.Bands] {
				sum += float64(v) * row[band]
			}
			coefficients[frame*normalizerOrders+order] = sum
			mean[order] += sum * weight
		}
	}
	inputs := make([]float32, 0, len(levelsDB)*normalizerInputs)
	for frame, level := range levelsDB {
		gate, voiced := clamp((level+60)/20, 0, 1), float32(0)
		if track.Voiced[frame] && level > voicedFloorDB {
			voiced = 1
		}
		for order, v := range coefficients[frame*normalizerOrders : (frame+1)*normalizerOrders] {
			inputs = append(inputs, float32((v-mean[order]/max(1, total))*gate))
		}
		inputs = append(inputs, float32(clamp(level, -60, 5)/15), voiced, 1)
	}
	state := n.input.Apply(inputs)
	for _, block := range n.blocks {
		block.Apply(state)
	}
	n.norm.Apply(state)
	output := n.output.Apply(state)
	result := make([]float64, len(output))
	for i, v := range output {
		result[i] = float64(v)
	}
	return result
}
