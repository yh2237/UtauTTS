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
