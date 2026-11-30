package refspeech

import (
	"errors"
	"math"

	"github.com/yh2237/UtauIDX/index"
	idxservice "github.com/yh2237/UtauIDX/service"
)

type AudioOptions struct {
	ContinuityBonus *float64
	CenterHz        float64
	PitchScale      float64
	PitchSemitones  *float64
	Logf            func(string)
}

func (e *Engine) SpeakAudio(idx *index.Index, world index.World, audio []float64, sampleRate int, options AudioOptions) (Speech, error) {
	if err := validateSynthesis(idx, world, options.ContinuityBonus); err != nil {
		return Speech{}, err
	}
	if len(audio) == 0 || sampleRate <= 0 {
		return Speech{}, errors.New("reference audio and a positive sample rate are required")
	}
	if shift := options.PitchSemitones; shift != nil && (math.IsNaN(*shift) || math.IsInf(*shift, 0)) {
		return Speech{}, errors.New("pitch semitones must be finite")
	}
	svc, err := e.convertService(world)
	if err != nil {
		return Speech{}, err
	}
	result, err := svc.ConvertWithIndex(idx, idxservice.ConvertRequest{
		Audio: audio, SampleRate: sampleRate, CenterHz: options.CenterHz,
		PitchScale: options.PitchScale, PitchSemitones: options.PitchSemitones,
		ContinuityBonus: options.ContinuityBonus, Logf: options.Logf,
	})
	if err != nil {
		return Speech{}, wrapNeedInference(err)
	}
	return Speech{Audio: result.Audio, SampleRate: result.SampleRate, F0: result.F0, AutomaticF0: result.AutomaticF0}, nil
}
