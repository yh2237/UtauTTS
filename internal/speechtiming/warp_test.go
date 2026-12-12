package speechtiming

import (
	"math"
	"reflect"
	"testing"
)

func warpTestFeatures() Features {
	const frames, fftSize = 40, 64
	bins := fftSize/2 + 1
	features := Features{Frames: frames, FFTSize: fftSize, SampleRate: 16000,
		F0: make([]float64, frames), Spectrum: make([]float64, frames*bins), Aperiodicity: make([]float64, frames*bins)}
	for frame := range features.F0 {
		features.F0[frame] = 200
	}
	for index := range features.Spectrum {
		features.Spectrum[index] = 1
		features.Aperiodicity[index] = .1
	}
	return features
}

func warpTestTimeline() Timeline {
	return Timeline{
		Spans:  []Span{{Label: "a", Start: 0, End: .2}, {Label: "i", Start: .2, End: .4}},
		Starts: []float64{0, .2},
		Ends:   []float64{.4},
	}
}

func TestWarpRejectsNonFiniteStrength(t *testing.T) {
	model, err := DefaultTarget()
	if err != nil {
		t.Fatal(err)
	}
	for _, strength := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		if _, err := Warp(model, warpTestTimeline(), warpTestFeatures(), strength); err == nil {
			t.Fatalf("strength %v was accepted", strength)
		}
	}
}

func TestWarpZeroStrengthReturnsInput(t *testing.T) {
	model, err := DefaultTarget()
	if err != nil {
		t.Fatal(err)
	}
	input := warpTestFeatures()
	output, err := Warp(model, warpTestTimeline(), input, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(output, input) {
		t.Fatal("zero strength changed features")
	}
}

func TestResampleTracksFollowPositions(t *testing.T) {
	got := resampleTracks([][]float64{{0, 10, 20}, nil}, []float64{0, .5, 2, 2.7, -1})
	want := [][]float64{{0, 5, 20, 20, 0}, nil}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("tracks = %v, want %v", got, want)
	}
	if resampleTracks(nil, []float64{0}) != nil {
		t.Fatal("nil tracks were allocated")
	}
}

func BenchmarkWarp(b *testing.B) {
	model, err := DefaultTarget()
	if err != nil {
		b.Fatal(err)
	}
	input := resampleFixture()
	labels := []string{"k", "a", "s", "i", "t", "o", "n", "e"}
	var timeline Timeline
	for start := 0.1; start+0.12 < float64(input.Frames)*FrameMS/1000-0.1; start += 0.12 {
		label := labels[len(timeline.Spans)%len(labels)]
		timeline.Spans = append(timeline.Spans, Span{Label: label, Start: start, End: start + 0.12})
		if len(timeline.Spans)%2 == 1 {
			timeline.Starts = append(timeline.Starts, start)
		}
	}
	timeline.Ends = []float64{timeline.Spans[len(timeline.Spans)-1].End}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Warp(model, timeline, input, 1); err != nil {
			b.Fatal(err)
		}
	}
}
