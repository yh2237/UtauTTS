package base

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/yh2237/UtauTTS/internal/sourceaudio"
	"github.com/yh2237/UtauTTS/internal/wavfile"
	"github.com/yh2237/audiodsp/wav"
)

var benchmarkCachedPCM *wav.PCM

func benchmarkSource() []float64 {
	wave := make([]float64, 4800)
	for i := range wave {
		wave[i] = .25 * math.Sin(2*math.Pi*220*float64(i)/16000)
	}
	return wave
}

// missはGo側のキャッシュだけを空にする。OSのファイルキャッシュは制御しない。
func BenchmarkWAVCache(b *testing.B) {
	path := filepath.Join(b.TempDir(), "source.wav")
	pcm := &wav.PCM{SampleRate: 16000, Channels: 1, Data: floatPCM(benchmarkSource())}
	if err := wavfile.Write(path, pcm); err != nil {
		b.Fatal(err)
	}
	for _, mode := range []string{"hit", "miss"} {
		b.Run(mode, func(b *testing.B) {
			ClearWAVCache()
			b.Cleanup(ClearWAVCache)
			if _, err := sourceaudio.ReadWav(path); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if mode == "miss" {
					b.StopTimer()
					ClearWAVCache()
					b.StartTimer()
				}
				var err error
				benchmarkCachedPCM, err = sourceaudio.ReadWav(path)
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
