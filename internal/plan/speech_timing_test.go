package plan

import (
	"math"
	"reflect"
	"testing"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/oto"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

func TestBuildUsesTargetPhoneLengthsAndAnchor(t *testing.T) {
	mora := linguistics.Mora{Text: "か", Vowel: "a", Phones: []linguistics.Phone{
		{Symbol: "k", Role: "onset"}, {Symbol: "a", Role: "nucleus"},
	}}
	selection := voicebank.Selection{
		Position: 0, Mora: mora, Alias: "か", Kind: voicebank.AliasCV,
		Entry: oto.Entry{Filename: "main.wav", Preutterance: 40, Fixed: 80},
	}
	got, err := Build(&voicebank.Bank{Root: "bank"}, "か", []linguistics.Mora{mora}, []voicebank.Selection{selection}, Config{
		MoraDurationMS: 100, PhoneLengthsMS: [][]float64{{70, 30}}, SingleCV: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if original := got.Units[0].OriginalTiming(); original.FixedMS != 80 || original.PreutteranceMS != 40 {
		t.Fatalf("original timing = %+v", original)
	}
	if got.PhoneTimingSource != "vowel-aligned" || len(got.PhoneTimings) != 2 {
		t.Fatalf("phone timing metadata=%q timings=%v", got.PhoneTimingSource, got.PhoneTimings)
	}
	if math.Abs(got.PhoneTimings[0].DurationMS-70) > 1e-9 || math.Abs(got.PhoneTimings[1].DurationMS-100) > 1e-9 {
		t.Fatalf("phone timings=%v", got.PhoneTimings)
	}
	if math.Abs(got.Units[0].ConsonantMS-110) > 1e-9 {
		t.Fatalf("consonant anchor=%v, want 110", got.Units[0].ConsonantMS)
	}
}

func TestTimelineKeepsSplitMoraAndUnequalPauses(t *testing.T) {
	morae := []linguistics.Mora{{Text: "a", Vowel: "a"}, {Text: "ka", Vowel: "a"}, {Pause: true}, {Pause: true}, {Text: "a", Vowel: "a"}, {Pause: true}, {Pause: true}}
	pick := func(i int) voicebank.Selection {
		return voicebank.Selection{Position: i, Mora: morae[i], Entry: oto.Entry{Filename: "x.wav", Preutterance: 60}}
	}
	second := pick(1)
	transition := pick(1)
	second.Transition, second.TransitionBeforeNote = &transition, true
	second.Endings = []voicebank.Selection{pick(1)}
	cfg := Config{MoraDurationsMS: []float64{180, 120, 85, 160, 120, 50, 80}, MetadataOnly: true}
	p, err := Build(&voicebank.Bank{}, "", morae, []voicebank.Selection{pick(0), second, pick(4)}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	outline, err := Outline(morae, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if p.Units[0].DurationMS != 120 || len(p.Units) != 5 || p.MoraTimings[0].DurationMS != 180 || p.MoraTimings[4].StartMS != 545 || p.MoraTimings[6].StartMS != 715 || !reflect.DeepEqual(p.MoraTimings, outline.MoraTimings) {
		t.Fatalf("timings=%+v units=%+v", p.MoraTimings, p.Units)
	}
}

func TestTimelineRejectsInvalidLengths(t *testing.T) {
	morae := []linguistics.Mora{{Text: "a", Phones: []linguistics.Phone{{Symbol: "a", Role: "nucleus"}}}}
	for _, lengths := range [][][]float64{nil, {}, {{}}, {{30, 50}}, {{-1}}, {{math.NaN()}}, {{math.Inf(1)}}} {
		if _, err := Outline(morae, Config{Placement: PlaceByPhoneSpan, PhoneLengthsMS: lengths}); err == nil {
			t.Errorf("accepted lengths %v", lengths)
		}
	}
}
