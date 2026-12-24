package acousticmodel

import (
	"errors"
	"math"

	"github.com/yh2237/UtauTTS/internal/spectralenvelope"
)

const (
	bankOrders              = 40
	transformInputs         = modelOrders + 1
	transformRidge          = 1000.0
	minimumAdaptationFrames = 20.0
)

type Adaptation struct {
	Voiced   Transform `json:"voiced"`
	Unvoiced Transform `json:"unvoiced"`
}

type Transform struct {
	Weight [bankOrders][transformInputs]float64 `json:"weight"`
	Bias   [bankOrders]float64                  `json:"bias"`
}

func (m *Model) Adapt(tracks []spectralenvelope.Track) (*Adaptation, error) {
	var voiced, unvoiced adaptationFrames
	for _, track := range tracks {
		levels := relativeLevels(track.LevelDB)
		normalized := m.normalizer.normalize(track, levels)
		for frame, level := range levels {
			weight := clamp((level+40)/10, 0, 1)
			if weight == 0 {
				continue
			}
			frames := &unvoiced
			if track.Voiced[frame] && level > voicedFloorDB {
				frames = &voiced
			}
			frames.weight += weight
			frames.items = append(frames.items, adaptationFrame{
				input:  adaptationInput(normalized[frame*modelOrders:(frame+1)*modelOrders], level),
				output: [bankOrders]float64(spectralenvelope.Cepstrum(track.Row(frame), 1, bankOrders+1)),
				weight: weight,
			})
		}
	}
	switch {
	case max(voiced.weight, unvoiced.weight) < minimumAdaptationFrames:
		return nil, errors.New("too little speech to adapt the acoustic model")
	case unvoiced.weight < minimumAdaptationFrames:
		unvoiced = voiced
	case voiced.weight < minimumAdaptationFrames:
		voiced = unvoiced
	}
	return &Adaptation{Voiced: fitTransform(voiced.items), Unvoiced: fitTransform(unvoiced.items)}, nil
}

func (a *Adaptation) transform(voiced bool) *Transform {
	if voiced {
		return &a.Voiced
	}
	return &a.Unvoiced
}

func (t *Transform) applyInto(dst []float64, input [transformInputs]float64) {
	copy(dst, t.Bias[:])
	for order := range bankOrders {
		sum := dst[order]
		for i, v := range input {
			sum += t.Weight[order][i] * v
		}
		dst[order] = sum
	}
}

func adaptationInput(coefficients []float64, levelDB float64) [transformInputs]float64 {
	var input [transformInputs]float64
	copy(input[:], coefficients)
	input[modelOrders] = clamp(levelDB, -50, 5) / 10
	return input
}

type adaptationFrames struct {
	items  []adaptationFrame
	weight float64
}

type adaptationFrame struct {
	input  [transformInputs]float64
	output [bankOrders]float64
	weight float64
}

func fitTransform(frames []adaptationFrame) Transform {
	var result Transform
	var center, scale [transformInputs]float64
	total := 0.0
	for _, frame := range frames {
		total += frame.weight
		for i, v := range frame.input {
			center[i] += frame.weight * v
		}
		for order, v := range frame.output {
			result.Bias[order] += frame.weight * v
		}
	}
	for i := range center {
		center[i] /= total
	}
	for order := range result.Bias {
		result.Bias[order] /= total
	}
	for _, frame := range frames {
		for i, v := range frame.input {
			scale[i] += frame.weight * (v - center[i]) * (v - center[i])
		}
	}
	for i := range scale {
		scale[i] = math.Sqrt(scale[i]/total) + 1e-6
	}

	var covariance [transformInputs][transformInputs]float64
	var target [transformInputs][bankOrders]float64
	for _, frame := range frames {
		var z [transformInputs]float64
		for i, v := range frame.input {
			z[i] = (v - center[i]) / scale[i]
		}
		for i := range z {
			weighted := frame.weight * z[i]
			for j := range i + 1 {
				covariance[i][j] += weighted * z[j]
			}
			for order, v := range frame.output {
				target[i][order] += weighted * v
			}
		}
	}
	for i := range covariance {
		covariance[i][i] += transformRidge
	}
	solve(&covariance, &target)
	for order := range result.Weight {
		for i := range target {
			weight := target[i][order] / scale[i]
			result.Weight[order][i] = weight
			result.Bias[order] -= weight * center[i]
		}
	}
	return result
}

func solve(a *[transformInputs][transformInputs]float64, b *[transformInputs][bankOrders]float64) {
	for i := range a {
		for j := range i + 1 {
			for k := range j {
				a[i][j] -= a[i][k] * a[j][k]
			}
			if i == j {
				a[i][i] = math.Sqrt(a[i][i])
			} else {
				a[i][j] /= a[j][j]
			}
		}
	}
	for column := range bankOrders {
		for i := range a {
			for k := range i {
				b[i][column] -= a[i][k] * b[k][column]
			}
			b[i][column] /= a[i][i]
		}
		for i := transformInputs - 1; i >= 0; i-- {
			for k := i + 1; k < transformInputs; k++ {
				b[i][column] -= a[k][i] * b[k][column]
			}
			b[i][column] /= a[i][i]
		}
	}
}
