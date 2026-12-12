package worldrender

import (
	"fmt"

	"github.com/yh2237/UtauTTS/internal/speechtiming"
)

type timingWarp struct {
	Strength float64
	Language string
	Timeline speechtiming.Timeline
}

func timingWarpFromJob(job *TimingWarp) *timingWarp {
	if job == nil || job.Strength <= 0 {
		return nil
	}
	timeline := speechtiming.Timeline{Starts: job.Starts, Ends: job.Ends}
	for _, span := range job.Spans {
		timeline.Spans = append(timeline.Spans, speechtiming.Span{Label: span.Label, Start: span.Start, End: span.End})
	}
	return &timingWarp{Strength: job.Strength, Language: job.Language, Timeline: timeline}
}

func applyTimingWarp(warp *timingWarp, sampleRate int, features *worldFeatures) error {
	if warp == nil || warp.Strength <= 0 || len(warp.Timeline.Spans) == 0 {
		return nil
	}
	model, err := speechtiming.DefaultTarget()
	if err != nil {
		return fmt.Errorf("load timing warp model: %w", err)
	}
	input := speechtiming.Features{
		Frames: features.Frames, FFTSize: features.FFTSize, SampleRate: sampleRate,
		F0: features.F0, Spectrum: features.Spectrum, Aperiodicity: features.Aperiodicity,
	}
	if features.LeftGain != nil {
		input.Tracks = [][]float64{features.LeftGain, features.RightGain}
	}
	warped, err := speechtiming.Warp(model, warp.Timeline, input, warp.Strength)
	if err != nil {
		return fmt.Errorf("timing warp: %w", err)
	}
	features.F0, features.Spectrum, features.Aperiodicity = warped.F0, warped.Spectrum, warped.Aperiodicity
	if features.LeftGain != nil {
		features.LeftGain, features.RightGain = warped.Tracks[0], warped.Tracks[1]
	}
	return nil
}
