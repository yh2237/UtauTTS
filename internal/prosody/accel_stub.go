//go:build !js

package prosody

func accelFrameTCNForward(state [][]float64, layers []SequencePitchLayer) ([][]float64, bool) {
	return nil, false
}
