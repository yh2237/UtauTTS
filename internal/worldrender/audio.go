package worldrender

import (
	"fmt"
	"math"

	"github.com/yh2237/UtauTTS/internal/sourceaudio"
	"github.com/yh2237/audiodsp/wav"
)

// readPCM16 は WAV ファイルを読み込み、モノラル float64 波形へ変換する。
func readPCM16(path string) (int, []float64, error) {
	pcm, mono, err := sourceaudio.ReadMono(path)
	if err != nil {
		return 0, nil, fmt.Errorf("read WAV %s: %w", path, err)
	}
	return pcm.SampleRate, mono, nil
}

func writePCM16(path string, sampleRate int, samples []float32) error {
	return wav.WriteFile(path, &wav.PCM{SampleRate: sampleRate, Channels: 1, Data: pcm16(samples)})
}

// pcm16は、ピークが0.98を超えるときだけ縮めて16bitにする。
func pcm16(samples []float32) []int16 {
	var peak float32
	for _, sample := range samples {
		if isFinite32(sample) && float32(math.Abs(float64(sample))) > peak {
			peak = float32(math.Abs(float64(sample)))
		}
	}
	scale := float32(1)
	if peak > 0.98 {
		scale = 0.98 / peak
	}
	data := make([]int16, len(samples))
	for index, sample := range samples {
		if !isFinite32(sample) {
			sample = 0
		}
		sample = max(-1, min(1, sample*scale))
		data[index] = int16(math.RoundToEven(float64(sample * 32767)))
	}
	return data
}

func isFinite32(value float32) bool {
	return !math.IsNaN(float64(value)) && !math.IsInf(float64(value), 0)
}
