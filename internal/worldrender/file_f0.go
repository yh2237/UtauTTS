package worldrender

import "github.com/yh2237/UtauTTS/internal/sourceaudio"

func AnalyzeFileF0(enginePath, audioPath string, frameMS float64) ([]float64, error) {
	if enginePath == "" {
		var err error
		if enginePath, err = ResolveEnginePath(); err != nil {
			return nil, err
		}
	}
	world, err := OpenWorld(enginePath)
	if err != nil {
		return nil, err
	}
	defer world.Close()
	pcm, samples, err := sourceaudio.ReadMono(audioPath)
	if err != nil {
		return nil, err
	}
	return world.F0(samples, pcm.SampleRate, frameMS)
}
