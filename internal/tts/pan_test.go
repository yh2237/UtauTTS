package tts

import (
	"math"
	"testing"

	"github.com/yh2237/audiodsp/wav"
)

func TestApplyPanKeepsCenteredAudioMono(t *testing.T) {
	pcm := &wav.PCM{SampleRate: 1000, Channels: 1, Data: []int16{1, 2, 3}}
	if got := ApplyPan(pcm, []PanSegment{{StartMS: 0}, {StartMS: 1}}); got != pcm {
		t.Fatalf("centered audio changed: %+v", got)
	}
}

func TestApplyPanRampsBetweenSegments(t *testing.T) {
	data := make([]int16, 200)
	for i := range data {
		data[i] = 1000
	}
	stereo := ApplyPan(&wav.PCM{SampleRate: 1000, Channels: 1, Data: data},
		[]PanSegment{{StartMS: 0, Pan: 0}, {StartMS: 100, Pan: 100}})
	if stereo.Channels != 2 || len(stereo.Data) != 400 {
		t.Fatalf("channels = %d, samples = %d", stereo.Channels, len(stereo.Data))
	}
	left := func(ms int) int16 { return stereo.Data[2*ms] }
	right := func(ms int) int16 { return stereo.Data[2*ms+1] }
	if left(50) != 1000 || right(50) != 1000 {
		t.Fatalf("center = %d/%d", left(50), right(50))
	}
	if want := int16(math.Round(1000 * math.Cos(math.Pi/4))); left(100) != want || right(100) != 1000 {
		t.Fatalf("boundary = %d/%d, want %d/1000", left(100), right(100), want)
	}
	if left(150) != 0 || right(150) != 1000 {
		t.Fatalf("right = %d/%d", left(150), right(150))
	}
}

func TestPanAtStaysContinuousBetweenCloseBoundaries(t *testing.T) {
	segments := []PanSegment{{StartMS: 0, Pan: 0}, {StartMS: 100, Pan: 100}, {StartMS: 105, Pan: -100}}
	index := 0
	previous := 0.0
	for step := 0; step <= 1600; step++ {
		ms := 80 + float64(step)/40
		for index+1 < len(segments) && ms >= segments[index+1].StartMS {
			index++
		}
		value := panAt(segments, index, ms)
		if step > 0 && math.Abs(value-previous) > 200/panRampMS/40+1e-9 {
			t.Fatalf("pan jumps from %.3f to %.3f at %.3f ms", previous, value, ms)
		}
		previous = value
	}
	if got := panAt(segments, 1, 102.5); math.Abs(got-(100*5-100*7.5)/panRampMS) > 1e-9 {
		t.Fatalf("pan at 102.5 ms = %.3f", got)
	}
}
