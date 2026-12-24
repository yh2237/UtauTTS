package base

import (
	"testing"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

func TestResolveWorldSpeechStrategy(t *testing.T) {
	profile := &voicebank.SpeechProfile{TransientMS: 40, TransientDurationMS: 10, TransientConfidence: 1, Applied: true}
	stop := func(phonemizer, aliasKind string, singleCV bool) *plan.Plan {
		return &plan.Plan{Phonemizer: phonemizer, SingleCV: singleCV, Morae: []linguistics.Mora{{Consonant: "k", Vowel: "a"}},
			Units: []plan.Unit{{Role: "mora", AliasKind: aliasKind, SpeechProfile: profile}}}
	}
	cases := []struct {
		name string
		plan *plan.Plan
		want worldSpeechStrategy
	}{
		{"japanese CV stop", stop("ja-kana", "CV", false), worldSpeechStrategy{stopProtected: true, preserveStopOnly: true}},
		{"japanese VCV stop", stop("ja-kana", "VCV", false), worldSpeechStrategy{stopProtected: true, preserveStopOnly: true}},
		{"single CV stop", stop("ja-kana", "CV", true), worldSpeechStrategy{singleCV: true, stopProtected: true}},
		{"english CV stop", stop("en-delta", "CV", false), worldSpeechStrategy{stopProtected: true, preserveStopOnly: true}},
		{"english VCV stop", stop("en-delta", "VCV", false), worldSpeechStrategy{stopProtected: true}},
		{"stretch adapted mora", &plan.Plan{Phonemizer: "ja-kana", Morae: []linguistics.Mora{{Vowel: "a"}},
			Units: []plan.Unit{{Role: "mora", StretchAdapted: true}}}, worldSpeechStrategy{stretch: true}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			builder := worldPlanner{plan: test.plan, format: FormatProfileFor(test.plan)}
			got := builder.resolveWorldSpeechStrategy(0, test.plan.SingleCV)
			if got != test.want {
				t.Fatalf("strategy = %+v, want %+v", got, test.want)
			}
		})
	}
}

func TestDiphthongTimingWithoutPreutterance(t *testing.T) {
	p := &plan.Plan{Phonemizer: linguistics.PhonemizerEnglishCV, Morae: []linguistics.Mora{{Vowel: "ow"}}, Units: []plan.Unit{{Role: "mora", CutoffMS: -500}}}
	builder := worldPlanner{plan: p, timing: &WorldPhrase{Processing: make([]WorldPhone, 1)}, format: FormatProfileFor(p)}
	envelope := make([]EnvelopePoint, 5)
	envelope[4].XMS = 120
	speech := builder.diphthongTiming(0, &RenderPhone{Envelope: envelope})
	if speech == nil || len(speech.Anchors) != 2 || speech.Anchors[0].TargetMS >= speech.Anchors[1].TargetMS {
		t.Fatalf("timing = %+v", speech)
	}
}

func TestCVVCPreBoundaryEnvelopeStaysMonotonic(t *testing.T) {
	timing := OpenUtauPhoneTiming{Preutter: 20, Overlap: 40, Overlapped: true, TailOverlap: 15}
	base := OpenUtauEnvelopeFromTiming(plan.Unit{DurationMS: 120}, timing)
	got := CVVCPreBoundaryEnvelope(base, timing)
	for i := 1; i < len(got); i++ {
		if got[i].XMS < got[i-1].XMS {
			t.Fatalf("non-monotonic envelope at %d: %+v", i, got)
		}
	}
	if got[len(got)-1].XMS != 0 {
		t.Fatalf("last XMS = %v, want 0", got[len(got)-1].XMS)
	}
}

func TestPhoneLevelsUsesShiftedClosureStart(t *testing.T) {
	p := &plan.Plan{
		Units: []plan.Unit{
			{Role: "mora", NoteStartMS: 0, DurationMS: 100, ClosureMS: 30},
			{Role: "mora", NoteStartMS: 100, DurationMS: 100},
		},
		PhoneTimings: []plan.PhoneTiming{
			{Symbol: "a", Role: "nucleus", StartMS: 20, DurationMS: 100, LevelDB: -10},
		},
	}
	phrase := &RenderPhrase{
		LeadingMS: 10,
		Phones: []RenderPhone{
			{NoteStartMS: 30, Volume: 100, Placement: OpenUtauPhoneTiming{Preutter: 0, Overlap: 0}},
			{NoteStartMS: 100, Volume: 100, Placement: OpenUtauPhoneTiming{Preutter: 0, Overlap: 0}},
		},
	}
	levels := phoneLevels(p, phrase)
	if len(levels) != 2 || levels[0].EndMS != 110 || levels[1].StartMS != 110 {
		t.Fatalf("levels = %+v", levels)
	}
}

func TestSpeechTimingUsesUnitPositionForSingleCVBoundary(t *testing.T) {
	p := &plan.Plan{
		Phonemizer: "ja-kana",
		SingleCV:   true,
		Morae: []linguistics.Mora{
			{Consonant: "", Vowel: "a"},
			{Pause: true},
			{Consonant: "", Vowel: "i"},
		},
		Units: []plan.Unit{
			{Role: "mora", Position: 0, AliasKind: "CV", DurationMS: 100},
			{Role: "mora", Position: 2, AliasKind: "CV", DurationMS: 100, PreutteranceMS: 20, ConsonantMS: 40},
		},
	}
	builder := worldPlanner{
		plan:   p,
		timing: &WorldPhrase{RenderPhrase: &RenderPhrase{}, Processing: make([]WorldPhone, 2)},
		format: FormatProfileFor(p),
	}
	phone := &RenderPhone{
		Timing: EffectiveTiming{PreutteranceMS: 20, ConsonantMS: 40},
	}
	speech := builder.speechTiming(1, phone, worldSpeechStrategy{singleCV: true})
	if speech == nil {
		t.Fatal("speech timing is nil")
	}
	if speech.VowelJoin {
		t.Fatalf("SingleCV boundary after pause should not set VowelJoin: %+v", speech)
	}
}
