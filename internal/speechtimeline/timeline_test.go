package speechtimeline

import (
	"math"
	"reflect"
	"testing"

	"github.com/yh2237/UtauTTS/internal/speechtiming"
)

func TestMoraPhones(t *testing.T) {
	cases := map[string][]string{
		"か": {"k", "a"}, "し": {"sh", "i"}, "つ": {"ts", "u"}, "ふ": {"f", "u"}, "じ": {"j", "i"},
		"きょ": {"ky", "o"}, "あ": {"a"}, "ん": {"N"}, "っ": {"cl"}, "を": {"o"},
		"てぃ": {"t", "i"}, "ふぁ": {"f", "a"}, "うぃ": {"w", "i"}, "ゔ": {"v", "u"},
	}
	for text, want := range cases {
		if got := moraPhones(text, ""); !reflect.DeepEqual(got, want) {
			t.Errorf("moraPhones(%q) = %v, want %v", text, got, want)
		}
	}
	if got := moraPhones("ー", "o"); !reflect.DeepEqual(got, []string{"o"}) {
		t.Errorf("long vowel = %v", got)
	}
	model, err := speechtiming.DefaultTarget()
	if err != nil {
		t.Fatal(err)
	}
	known := map[string]bool{}
	for _, phone := range model.Phones() {
		known[phone] = true
	}
	for text := range cases {
		for _, phone := range moraPhones(text, "") {
			if !known[phone] {
				t.Errorf("phone %q of %q is not in the model", phone, text)
			}
		}
	}
}

func TestProsodyPhonesPlacesConsonantsInsideMorae(t *testing.T) {
	phones := ProsodyPhones([]speechtiming.Mora{
		{Text: "か", NoteStartMS: 0, DurationMS: 100},
		{Text: "ー", NoteStartMS: 100, DurationMS: 100},
		{Text: "さ", NoteStartMS: 300, DurationMS: 200},
	}, 60)
	want := []speechtiming.Span{
		{Label: "k", Start: 0, End: 0.04}, {Label: "a", Start: 0.04, End: 0.1}, {Label: "a", Start: 0.1, End: 0.2},
		{Label: "sil", Start: 0.2, End: 0.3}, {Label: "s", Start: 0.3, End: 0.35}, {Label: "a", Start: 0.35, End: 0.5},
		{Label: "sil", Start: 0.5, End: 0.6},
	}
	if len(phones) != len(want) {
		t.Fatalf("phones = %v, want %v", phones, want)
	}
	for i, phone := range phones {
		if phone.Label != want[i].Label || math.Abs(phone.Start-want[i].Start) > 1e-9 || math.Abs(phone.End-want[i].End) > 1e-9 {
			t.Fatalf("phones[%d] = %v, want %v", i, phone, want[i])
		}
	}
}

func TestPhoneTimelineMarksPhraseEnds(t *testing.T) {
	morae := []speechtiming.Mora{
		{Text: "か", NoteStartMS: 0, DurationMS: 120, EffectivePreutteranceMS: 40},
		{Text: "な", NoteStartMS: 120, DurationMS: 120, EffectivePreutteranceMS: 30},
		{Text: "た", NoteStartMS: 400, DurationMS: 120, EffectivePreutteranceMS: 40},
	}
	timeline := PhoneTimeline(morae, 50, 80)
	starts, ends, spans := timeline.Starts, timeline.Ends, timeline.Spans
	if !reflect.DeepEqual(starts, []float64{0.05, 0.17, 0.45}) {
		t.Fatalf("starts = %v", starts)
	}
	if len(ends) != 2 || math.Abs(ends[0]-0.29) > 1e-9 || math.Abs(ends[1]-0.57) > 1e-9 {
		t.Fatalf("ends = %v", ends)
	}
	if spans[0].Label != "sil" || spans[1].Label != "k" || spans[2].Label != "a" {
		t.Fatalf("spans = %v", spans[:3])
	}
}
