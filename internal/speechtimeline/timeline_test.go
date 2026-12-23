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
