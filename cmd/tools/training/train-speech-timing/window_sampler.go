package main

import (
	"fmt"
	"math/rand/v2"
	"slices"
)

type sampledWindow struct{ index, start int }

type windowSamplerState struct {
	Frames     []int
	WindowSize int
	BatchSize  int
	Random     []byte
}

type windowSampler struct {
	frames     []int
	windowSize int
	batchSize  int
	source     *rand.PCG
	random     *rand.Rand
}

func newWindowSampler(frames []int, windowSize, batchSize int, seed uint64) *windowSampler {
	source := rand.NewPCG(seed, seed^0x9e3779b97f4a7c15)
	return &windowSampler{slices.Clone(frames), windowSize, batchSize, source, rand.New(source)}
}

func (s *windowSampler) batch() []sampledWindow {
	windows := make([]sampledWindow, s.batchSize)
	for i := range windows {
		index := s.random.IntN(len(s.frames))
		windows[i] = sampledWindow{index, s.random.IntN(max(1, s.frames[index]-s.windowSize+1))}
	}
	return windows
}

func (s *windowSampler) state() (windowSamplerState, error) {
	random, err := s.source.MarshalBinary()
	return windowSamplerState{s.frames, s.windowSize, s.batchSize, random}, err
}

func (s *windowSampler) loadState(state windowSamplerState) error {
	if !slices.Equal(state.Frames, s.frames) || state.WindowSize != s.windowSize || state.BatchSize != s.batchSize {
		return fmt.Errorf("window sampler state does not match configuration")
	}
	if err := s.source.UnmarshalBinary(state.Random); err != nil {
		return fmt.Errorf("window sampler random state: %w", err)
	}
	return nil
}
