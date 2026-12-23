package speechtiming

import (
	"reflect"
	"testing"
)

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
		if _, err := Warp(model, timeline, input); err != nil {
			b.Fatal(err)
		}
	}
}
