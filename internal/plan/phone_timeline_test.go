package plan

import (
	"math"
	"testing"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/prosody"
)

func TestVowelAlignedPhones(t *testing.T) {
	phone := func(symbol, role string) linguistics.Phone { return linguistics.Phone{Symbol: symbol, Role: role} }
	morae := []linguistics.Mora{
		{Phones: []linguistics.Phone{phone("s", "onset"), phone("ih", "nucleus")}},
		{Phones: []linguistics.Phone{phone("t", "onset"), phone("iy", "nucleus"), phone("z", "coda")}},
	}
	lengths := [][]float64{{80, 100}, {60, 120, 90}}
	timings := []prosody.MoraTiming{{StartMS: 0, DurationMS: 200}, {StartMS: 200, DurationMS: 105}}
	want := []struct{ start, duration float64 }{{-80, 80}, {0, 140}, {140, 60}, {200, 60}, {260, 45}}
	got := VowelAlignedPhones(morae, lengths, timings)
	if len(got) != len(want) {
		t.Fatalf("got %d phones, want %d", len(got), len(want))
	}
	for i, phone := range got {
		if math.Abs(phone.StartMS-want[i].start) > 1e-9 || math.Abs(phone.DurationMS-want[i].duration) > 1e-9 {
			t.Fatalf("%s: %.1f + %.1f ms, want %.1f + %.1f", phone.Symbol, phone.StartMS, phone.DurationMS, want[i].start, want[i].duration)
		}
	}
}

func TestUnreleasedCodaStopsBeforeTheRecordedBurst(t *testing.T) {
	phones := []PhoneTiming{
		{Symbol: "i", Role: "nucleus", StartMS: 0, DurationMS: 80},
		{Symbol: "t\u031a", Role: "coda", StartMS: 80, DurationMS: 90},
		{Symbol: "t\u0348", Role: "onset", StartMS: 170, DurationMS: 60},
		{Symbol: "a", Role: "nucleus", StartMS: 230, DurationMS: 150},
	}
	units := []phoneUnit{
		{unit: Unit{Alias: "i", Role: "mora", PreutteranceMS: 20}, first: 0, boundary: 0, last: 0},
		{unit: Unit{Alias: "i t", Role: "ending", PreutteranceMS: 300}, first: 0, boundary: 1, last: 1, unreleased: true, closureMS: 240, releaseMS: 285, lengthMS: 360},
		{unit: Unit{Alias: "dda", Role: "mora", PreutteranceMS: 40}, first: 2, boundary: 3, last: 3},
	}
	placePhraseUnits(units, phones, 60)
	coda := units[1].unit
	source, target := coda.SpeechSourceAnchorsMS, coda.SpeechTargetAnchorsMS
	if len(source) != 3 || source[1] != 240 || coda.NoteStartMS+target[1] != 80 {
		t.Fatalf("closure at %v -> %v from %v ms, want 240 -> 80", source, target, coda.NoteStartMS)
	}
	if source[2] >= 285 || coda.NoteStartMS+target[2] < 170 {
		t.Fatalf("closure held to %v -> %v, want before the burst and up to the next phone", source[2], coda.NoteStartMS+target[2])
	}
}
