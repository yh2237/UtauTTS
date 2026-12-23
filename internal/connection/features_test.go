package connection

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/yh2237/UtauTTS/internal/acoustic"
	"github.com/yh2237/UtauTTS/internal/oto"
	"github.com/yh2237/UtauTTS/internal/wavfile"
	"github.com/yh2237/audiodsp/wav"
)

func TestBoundaryClampsFrameAtStartOfWAV(t *testing.T) {
	path := filepath.Join(t.TempDir(), "start.wav")
	const sampleRate = 16000
	data := make([]int16, sampleRate/4)
	for index := range data {
		data[index] = int16(8000 * math.Sin(2*math.Pi*220*float64(index)/sampleRate))
	}
	if err := wavfile.Write(path, &wav.PCM{SampleRate: sampleRate, Channels: 1, Data: data}); err != nil {
		t.Fatal(err)
	}
	boundary := NewExtractor().Boundary(oto.Entry{Filename: path, Offset: 0, Preutterance: 10})
	if !boundary.Incoming.Valid {
		t.Fatal("incoming boundary at WAV start was not clamped to a valid frame")
	}
}

func TestPairMeasuresPitchSynchronousWaveformCorrelation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tone.wav")
	const sampleRate = 16000
	data := make([]int16, sampleRate/2)
	for index := range data {
		data[index] = int16(8000 * math.Sin(2*math.Pi*220*float64(index)/sampleRate))
	}
	if err := wavfile.Write(path, &wav.PCM{SampleRate: sampleRate, Channels: 1, Data: data}); err != nil {
		t.Fatal(err)
	}
	extractor := NewExtractor()
	left := oto.Entry{Filename: path, Offset: 20, Fixed: 60, Preutterance: 30, Overlap: 10}
	right := oto.Entry{Filename: path, Offset: 180, Fixed: 60, Preutterance: 30, Overlap: 10}
	features := extractor.Pair(left, right)
	if features.WaveformCorrelation < 0.95 {
		t.Fatalf("correlation=%f", features.WaveformCorrelation)
	}
}

func TestContextVCVAliasSoftensExpectedClosurePenalty(t *testing.T) {
	base := PairFeatures{
		PreviousOutgoing: acoustic.Frame{Valid: true, F0Hz: 220, RMSDB: -18},
		CurrentIncoming:  acoustic.Frame{Valid: true, F0Hz: 0, RMSDB: -42},
		SpectrumDelta:    20, RMSDelta: 20, VoicingMismatch: true,
	}
	withoutContext := HandcraftedScore(base)
	base.CurrentVCV = true
	withContext := HandcraftedScore(base)
	if withContext <= withoutContext {
		t.Fatalf("VCV closure score = %.3f, ordinary score = %.3f", withContext, withoutContext)
	}
}

func TestIsContextVCVAliasOnlyRecognizesKanaContexts(t *testing.T) {
	for _, test := range []struct {
		alias string
		want  bool
	}{
		{alias: "a か", want: true},
		{alias: "あ か", want: true},
		{alias: "- しょ C4", want: true},
		{alias: "a k", want: false},
		{alias: "か", want: false},
	} {
		if got := IsContextVCVAlias(test.alias); got != test.want {
			t.Fatalf("IsContextVCVAlias(%q) = %v, want %v", test.alias, got, test.want)
		}
	}
}

func TestSourceContinuityScoreConsidersAnchorDistance(t *testing.T) {
	near := PairFeatures{ForwardInSource: true, SourceAnchorDistanceMS: 100}
	far := PairFeatures{ForwardInSource: true, SourceAnchorDistanceMS: 2500}
	nearScore, farScore := HandcraftedScore(near), HandcraftedScore(far)
	if nearScore <= farScore {
		t.Fatalf("near=%f far=%f, want near > far", nearScore, farScore)
	}
	if nearScore > 9 || farScore < 6 {
		t.Fatalf("forward continuity out of range: near=%f far=%f", nearScore, farScore)
	}
}

func TestHandcraftedScoreBoundsBonusAndPenalty(t *testing.T) {
	frame := acoustic.Frame{Valid: true, F0Hz: 220, RMSDB: -18}
	for _, test := range []struct {
		name          string
		better, worse PairFeatures
	}{
		{"waveform correlation", PairFeatures{WaveformCorrelation: 1}, PairFeatures{WaveformCorrelation: 0}},
		{"spectral tilt", PairFeatures{SpectralTiltDelta: 1}, PairFeatures{SpectralTiltDelta: 100}},
	} {
		test.better.PreviousOutgoing, test.better.CurrentIncoming = frame, frame
		test.worse.PreviousOutgoing, test.worse.CurrentIncoming = frame, frame
		better, worse := HandcraftedScore(test.better), HandcraftedScore(test.worse)
		if better <= worse || better-worse > 4+1e-9 {
			t.Errorf("%s: better=%f worse=%f, want a difference in (0, 4]", test.name, better, worse)
		}
	}
}

func BenchmarkPairRepeated(b *testing.B) {
	path := filepath.Join(b.TempDir(), "tone.wav")
	const sampleRate = 16000
	data := make([]int16, sampleRate/2)
	for index := range data {
		data[index] = int16(8000 * math.Sin(2*math.Pi*220*float64(index)/sampleRate))
	}
	if err := wavfile.Write(path, &wav.PCM{SampleRate: sampleRate, Channels: 1, Data: data}); err != nil {
		b.Fatal(err)
	}
	extractor := NewExtractor()
	left := oto.Entry{Filename: path, Offset: 20, Fixed: 60, Preutterance: 30, Overlap: 10}
	right := oto.Entry{Filename: path, Offset: 180, Fixed: 60, Preutterance: 30, Overlap: 10}
	_ = extractor.Pair(left, right)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_ = extractor.Pair(left, right)
	}
}
