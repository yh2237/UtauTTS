//go:build !js

package speechtiming

func (m *TCN) accelPredictF0(x []float32, frames, inputs int) ([]float32, bool) {
	return nil, false
}

func accelResample(inSpec, inAp, positions []float64, frames, bins int) ([]float64, []float64, bool) {
	return nil, nil, false
}
