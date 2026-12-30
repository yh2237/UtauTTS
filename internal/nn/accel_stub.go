//go:build !js

package nn

type accelerator struct{}

func (accelerator) accelerate([]block, []float32) bool { return false }
