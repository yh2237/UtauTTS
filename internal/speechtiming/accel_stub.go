//go:build !js

package speechtiming

func (m *TCN) accelPredictProsody(x []float32, frames, inputs int, wantEnergy bool) ([]float32, []float32, bool) {
	return nil, nil, false
}

func accelResample(inSpec, inAp, positions []float64, frames, bins int) ([]float64, []float64, bool) {
	return nil, nil, false
}
