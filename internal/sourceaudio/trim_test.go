package sourceaudio

import (
	"testing"

	"github.com/yh2237/audiodsp/wav"
)

func TestTrimFrames(t *testing.T) {
	pcm := &wav.PCM{SampleRate: 1000, Channels: 2, Data: make([]int16, 2000)}
	for _, tc := range []struct {
		name          string
		offset, blank float64
		start, end    int
	}{
		{"positive blank", 100, 200, 100, 800},
		{"negative blank is length from offset", 100, -300, 100, 400},
	} {
		if start, end, err := TrimFrames(pcm, tc.offset, tc.blank); err != nil || start != tc.start || end != tc.end {
			t.Errorf("%s: %d, %d, %v, want %d, %d", tc.name, start, end, err, tc.start, tc.end)
		}
	}
}

func TestTrimFramesRejectsOverflowingOffsets(t *testing.T) {
	pcm := &wav.PCM{SampleRate: 44100, Channels: 1, Data: make([]int16, 4410)}
	for _, tc := range []struct{ offset, blank float64 }{
		{3e17, 0},
		{0, 3e17},
		{0, -3e17},
		{1e308, 0},
	} {
		if start, end, err := TrimFrames(pcm, tc.offset, tc.blank); err == nil {
			t.Fatalf("TrimFrames(%v, %v) = %d, %d, nil", tc.offset, tc.blank, start, end)
		}
	}
}

func TestTrimFramesRejectsNilAndEmptyRange(t *testing.T) {
	if _, _, err := TrimFrames(nil, 0, 0); err == nil {
		t.Fatal("nil PCM accepted")
	}
	if _, _, err := TrimFrames(&wav.PCM{SampleRate: 1000, Channels: 1, Data: make([]int16, 10)}, 20, 0); err == nil {
		t.Fatal("offset past the end accepted")
	}
}
