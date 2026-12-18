package worldrender

import "github.com/yh2237/UtauTTS/internal/sourceaudio"

// AnalyzeFileF0は、WAVファイルのF0をフレームごとに返す。enginePathが空ならruntimeから探す。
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
	f0, _, _, _, err := world.Analyze(samples, pcm.SampleRate, frameMS, 0)
	return f0, err
}
