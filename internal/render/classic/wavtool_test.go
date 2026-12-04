//go:build !js

package classic

import (
	"math"
	"testing"
)

func TestWavtoolRestsPlaceEachNoteHead(t *testing.T) {
	// 1つ目のノートは10msから。2つ目は休符を挟んで500msから、先行発声の重なり30ms。
	items := []externalWavtoolItem{
		{positionMS: 10, durationMS: 200, durationCorrection: 60},
		{positionMS: 500, durationMS: 200, durationCorrection: 80, overlapMS: 30},
	}
	head, rests := wavtoolRests(items)
	if head != 0 {
		t.Fatalf("head = %v, want 0", head)
	}
	// 1つ目の後の出力の末尾は 10+260=270。2つ目は末尾−30に置かれるので、休符は 500−(270−30)=260。
	if math.Abs(rests[0]-10) > 1e-9 || math.Abs(rests[1]-260) > 1e-9 {
		t.Fatalf("rests = %v, want [10 260]", rests)
	}
}

func TestWavtoolRestsShiftNegativeHead(t *testing.T) {
	items := []externalWavtoolItem{
		{positionMS: -40, durationMS: 100, durationCorrection: 40},
		{positionMS: 100, durationMS: 100},
	}
	head, rests := wavtoolRests(items)
	if head != 40 {
		t.Fatalf("head = %v, want 40", head)
	}
	// 40msずらすと1つ目は0から、末尾は140。2つ目は140からで休符は要らない。
	if rests[0] != 0 || rests[1] != 0 {
		t.Fatalf("rests = %v, want [0 0]", rests)
	}
}
