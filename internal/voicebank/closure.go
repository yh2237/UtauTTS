package voicebank

import (
	"math"

	"github.com/yh2237/UtauTTS/internal/oto"
	"github.com/yh2237/UtauTTS/internal/sourceaudio"
)

const (
	closureWindowMS = 5.0
	closureReachMS  = 60.0
	closureDropDB   = 3.0
)

func (b *Bank) ExtendToClosure(entry oto.Entry) oto.Entry {
	pcm, wave, err := sourceaudio.TrimmedMono(entry.Filename, entry.Offset, 0)
	if err != nil {
		return entry
	}
	_, trimmed, err := sourceaudio.TrimmedMono(entry.Filename, entry.Offset, entry.Blank)
	if err != nil {
		return entry
	}
	frames := func(ms float64) int { return int(ms * float64(pcm.SampleRate) / 1000) }
	window, end := max(1, frames(closureWindowMS)), len(trimmed)
	level := func(end int) float64 {
		sum := 0.0
		for i := max(1, end-window); i < end; i++ {
			delta := wave[i] - wave[i-1]
			sum += delta * delta
		}
		return 10 * math.Log10(sum/float64(window)+1e-12)
	}
	quietest := end
	for i := max(window, frames(entry.Preutterance)); i <= min(len(wave), end+frames(closureReachMS)); i += max(1, window/5) {
		if level(i) < level(quietest) {
			quietest = i
		}
	}
	if quietest > end && level(quietest) < level(end)-closureDropDB {
		entry.Blank = -float64(quietest) * 1000 / float64(pcm.SampleRate)
	}
	return entry
}
