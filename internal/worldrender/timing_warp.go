package worldrender

import (
	"fmt"

	"github.com/yh2237/UtauTTS/internal/speechtiming"
)

func applyTimingWarp(warp *TimingWarp, sampleRate int, features *worldFeatures) error {
	if warp == nil {
		return nil
	}
	input := speechtiming.Features{
		Frames: features.Frames, FFTSize: features.FFTSize, SampleRate: sampleRate,
		F0: features.F0, Spectrum: features.Spectrum, Aperiodicity: features.Aperiodicity,
	}
	if features.LeftGain != nil {
		input.Tracks = [][]float64{features.LeftGain, features.RightGain}
	}
	warped, err := speechtiming.Warp(warp.Model, warp.Timeline, input)
	if err != nil {
		return fmt.Errorf("timing warp: %w", err)
	}
	features.F0, features.Spectrum, features.Aperiodicity = warped.F0, warped.Spectrum, warped.Aperiodicity
	if features.LeftGain != nil {
		features.LeftGain, features.RightGain = warped.Tracks[0], warped.Tracks[1]
	}
	return nil
}
