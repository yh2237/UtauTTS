package base

import (
	"math"
	"testing"

	"github.com/yh2237/UtauTTS/internal/plan"
)

func TestCodaOverlapReservesAudibleTail(t *testing.T) {
	units := []plan.Unit{{Role: "ending", NoteStartMS: 0, DurationMS: 41.263, PreutteranceMS: 250, OverlapMS: 83.333, CodaPhones: []string{"k"}},
		{Role: "ending", NoteStartMS: 41.263, DurationMS: 118, PreutteranceMS: 74.324, CodaPhones: []string{"s", "t"}}}
	before, _ := OpenUtauPhoneTimingsWithCoda(units, "", false)
	after, _ := OpenUtauPhoneTimingsWithCoda(units, "", true)
	oldTail := units[0].DurationMS - before[0].TailIntrude + before[0].TailOverlap
	tail := units[0].DurationMS - after[0].TailIntrude + after[0].TailOverlap
	if oldTail >= 10 || tail < 19.99 {
		t.Fatal(oldTail, tail)
	}
	units[0].CodaPhones = nil
	unchanged, _ := OpenUtauPhoneTimingsWithCoda(units, "", true)
	if unchanged[0] != before[0] || unchanged[1] != before[1] {
		t.Fatal("optional ending changed")
	}
}

func TestCodaBoundaryLimitsNextOnsetIntrusion(t *testing.T) {
	units := []plan.Unit{
		{Role: "ending", NoteStartMS: 0, DurationMS: 65, PreutteranceMS: 250, OverlapMS: 83.333, CodaPhones: []string{"t"}},
		{Role: "mora", NoteStartMS: 65, DurationMS: 100, PreutteranceMS: 74.324, OverlapMS: 30},
	}
	timings, _ := OpenUtauPhoneTimingsWithCoda(units, "", true)
	if !timings[1].CodaLimited {
		t.Fatal("coda boundary not limited")
	}
	tail := units[0].DurationMS - timings[0].TailIntrude + timings[0].TailOverlap
	if tail < CodaBoundaryMinTailMS-1e-9 {
		t.Fatalf("audible coda tail = %v", tail)
	}
	units[0].CodaPhones = nil
	plain, _ := OpenUtauPhoneTimingsWithCoda(units, "", true)
	if plain[1].CodaLimited || plain[1] == timings[1] {
		t.Fatalf("non-coda boundary changed: %+v", plain[1])
	}
}

func TestCodaBoundaryOverlapClampsAndSkipsShortCoda(t *testing.T) {
	if _, _, limited := CodaBoundaryOverlapMS(20, 100, 10); limited {
		t.Fatal("short coda must not be limited")
	}
	preutterance, overlap, limited := CodaBoundaryOverlapMS(65, 100, 40)
	if !limited || math.Abs(preutterance-35) > 1e-9 || math.Abs(overlap-CodaBoundaryMaxOverlapMS) > 1e-9 {
		t.Fatalf("preutterance=%v overlap=%v limited=%v", preutterance, overlap, limited)
	}
	if _, overlap, limited := CodaBoundaryOverlapMS(20, 100, 40); !limited || math.Abs(overlap-CodaBoundaryMaxOverlapMS) > 1e-9 {
		t.Fatalf("short coda overlap=%v limited=%v", overlap, limited)
	}
	if p, _, limited := CodaBoundaryOverlapMS(65, 10, 5); limited || p != 10 {
		t.Fatalf("small intrusion changed: p=%v limited=%v", p, limited)
	}
}

func TestOpenUtauAdjacentFloatingPointGapTolerance(t *testing.T) {
	units := []plan.Unit{
		{Role: "mora", NoteStartMS: 550.0, DurationMS: 128.1, PreutteranceMS: 66.0, OverlapMS: 36.7},
		{Role: "ending", NoteStartMS: 550.0 + 128.1 + 1e-12, DurationMS: 54.9, PreutteranceMS: 250.0, OverlapMS: 83.3, CodaPhones: []string{"k"}},
	}
	timings, _ := OpenUtauPhoneTimingsWithCoda(units, "", true)
	if timings[1].Preutter < 50 {
		t.Fatalf("floating-point gap clamped preutterance to %.6f, want >= 50", timings[1].Preutter)
	}
	if !timings[1].Overlapped {
		t.Fatal("expected adjacent unit to be overlapped")
	}
}
