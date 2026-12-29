package voicebank

import (
	"math"
	"os"

	"github.com/yh2237/UtauTTS/internal/acoustic"
	"github.com/yh2237/UtauTTS/internal/oto"
	"github.com/yh2237/UtauTTS/internal/sourceaudio"
)

const (
	consonantReachMS      = 180.0
	minimumConsonantMS    = 14.0
	minimumClosureMS      = 12.0
	minimumFricationMS    = 20.0
	closureMinimumDepthDB = 9.0
	closureEdgeShare      = 0.4
	silentOnsetDB         = 26.0

	spectrumHopMS    = 2.0
	spectrumWindowMS = 10.0
	spectrumBands    = 16
	splitMinimumGain = 0.35
)

type ConsonantSpan struct {
	StartMS, ReleaseMS, LengthMS float64
	AfterClosure                 bool
}

func (span ConsonantSpan) HasClosure() bool {
	return span.ReleaseMS-span.StartMS >= minimumClosureMS
}

type consonantSpanKey struct {
	entry  oto.Entry
	closed bool
}

type measuredConsonantSpan struct {
	span          ConsonantSpan
	ok            bool
	size, modTime int64
}

func (b *Bank) ConsonantSpan(entry oto.Entry, closed bool) (ConsonantSpan, bool) {
	info, err := os.Stat(entry.Filename)
	if err != nil {
		return ConsonantSpan{}, false
	}
	key, size, modTime := consonantSpanKey{entry, closed}, info.Size(), info.ModTime().UnixNano()
	b.validationMu.Lock()
	cached, found := b.consonantSpans[key]
	b.validationMu.Unlock()
	if found && cached.size == size && cached.modTime == modTime {
		return cached.span, cached.ok
	}
	span, ok := measureConsonantSpan(entry, closed)
	b.validationMu.Lock()
	defer b.validationMu.Unlock()
	if b.consonantSpans == nil || len(b.consonantSpans) >= 4096 {
		b.consonantSpans = make(map[consonantSpanKey]measuredConsonantSpan)
	}
	b.consonantSpans[key] = measuredConsonantSpan{span, ok, size, modTime}
	return span, ok
}

func measureConsonantSpan(entry oto.Entry, closed bool) (ConsonantSpan, bool) {
	pcm, wave, err := sourceaudio.TrimmedMono(entry.Filename, entry.Offset, entry.Blank)
	if err != nil || pcm.SampleRate <= 0 {
		return ConsonantSpan{}, false
	}
	span := ConsonantSpan{LengthMS: float64(len(wave)) * 1000 / float64(pcm.SampleRate)}
	if span.LengthMS < entry.Preutterance+20 {
		return ConsonantSpan{}, false
	}
	if entry.Preutterance < minimumConsonantMS {
		return span, closed
	}
	source := consonantSource{wave: wave, rate: pcm.SampleRate, fromMS: max(0, entry.Preutterance-consonantReachMS), vowelMS: entry.Preutterance, connected: IsContextVCVAlias(entry.Alias)}
	start, release := source.closure()
	if closed {
		span.StartMS, span.ReleaseMS = start, release
		return span, true
	}
	span.StartMS = source.start()
	if release-start > minimumClosureMS && release > span.StartMS && release < entry.Preutterance-minimumFricationMS {
		span.StartMS, span.AfterClosure = release, true
	}
	return span, true
}

type consonantSource struct {
	wave            []float64
	rate            int
	fromMS, vowelMS float64
	connected       bool
}

func (s consonantSource) window(centerMS, widthMS float64) []float64 {
	first := max(0, int((centerMS-widthMS/2)*float64(s.rate)/1000))
	last := min(len(s.wave), int((centerMS+widthMS/2)*float64(s.rate)/1000))
	return s.wave[min(first, last):last]
}

func (s consonantSource) closure() (startMS, releaseMS float64) {
	level := func(ms float64) float64 {
		values, sum := s.window(ms, 6), 0.0
		for i := 1; i < len(values); i++ {
			delta := values[i] - values[i-1]
			sum += delta * delta
		}
		return 10 * math.Log10(sum/float64(max(1, len(values)))+1e-10)
	}
	vowel := 0.0
	for k := range 10 {
		vowel += level(s.vowelMS+15+float64(k)*5) / 10
	}
	quietest, lowest := s.vowelMS, vowel
	for ms := s.fromMS; ms < s.vowelMS+4; ms++ {
		if v := level(ms); v <= lowest {
			quietest, lowest = ms, v
		}
	}
	if vowel-lowest < closureMinimumDepthDB {
		return s.start(), s.vowelMS
	}
	edge := lowest + closureEdgeShare*(vowel-lowest)
	startMS, releaseMS = quietest, quietest
	for releaseMS < s.vowelMS && level(releaseMS) < edge {
		releaseMS++
	}
	for startMS > s.fromMS && level(startMS-1) < edge {
		startMS--
	}
	return startMS, releaseMS
}

func (s consonantSource) start() float64 {
	var spectra [][]float64
	var levels []float64
	peak := math.Inf(-1)
	for ms := s.fromMS; ms < s.vowelMS-4; ms += spectrumHopMS {
		values := s.window(ms, spectrumWindowMS)
		spectra = append(spectra, acoustic.LogSpectrum(values, s.rate, spectrumBands, 100, 10000))
		levels = append(levels, acoustic.DB(acoustic.RMS(values)))
		peak = max(peak, levels[len(levels)-1])
	}
	if len(spectra) < 4 {
		return s.fromMS
	}
	first := 0
	for first < len(levels)-3 && levels[first] < peak-silentOnsetDB {
		first++
	}
	if s.connected {
		first = max(first, splitSpectra(spectra, int(minimumConsonantMS/spectrumHopMS)-2))
	}
	return s.fromMS + float64(first)*spectrumHopMS
}

func splitSpectra(spectra [][]float64, tail int) int {
	spread := func(rows [][]float64) float64 {
		total := 0.0
		for band := range spectrumBands {
			sum, square := 0.0, 0.0
			for _, row := range rows {
				v := max(row[band], -70)
				sum += v
				square += v * v
			}
			total += square - sum*sum/float64(len(rows))
		}
		return total
	}
	whole := spread(spectra)
	best, lowest := 0, whole
	for at := 3; at <= len(spectra)-tail; at++ {
		if v := spread(spectra[:at]) + spread(spectra[at:]); v < lowest {
			best, lowest = at, v
		}
	}
	if whole-lowest < splitMinimumGain*whole {
		return 0
	}
	return best
}
