package base

import (
	"cmp"
	"slices"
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
		name  string
		plan  *plan.Plan
		phone RenderPhone
		want  worldSpeechStrategy
	}{
		{"japanese CV stop", stop("ja-kana", "CV", false), RenderPhone{}, worldSpeechStrategy{stopProtected: true, preserveStopOnly: true}},
		{"japanese VCV stop", stop("ja-kana", "VCV", false), RenderPhone{}, worldSpeechStrategy{stopProtected: true, preserveStopOnly: true}},
		{"single CV stop", stop("ja-kana", "CV", true), RenderPhone{}, worldSpeechStrategy{singleCV: true, stopProtected: true}},
		{"english CV stop", stop("en-delta", "CV", false), RenderPhone{}, worldSpeechStrategy{stopProtected: true, preserveStopOnly: true}},
		{"english VCV stop", stop("en-delta", "VCV", false), RenderPhone{}, worldSpeechStrategy{stopProtected: true}},
		{"stretch adapted mora", &plan.Plan{Phonemizer: "ja-kana", Morae: []linguistics.Mora{{Vowel: "a"}},
			Units: []plan.Unit{{Role: "mora"}}}, RenderPhone{Timing: EffectiveTiming{StretchAdapted: true}}, worldSpeechStrategy{stretch: true}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			builder := worldPlanner{plan: test.plan, format: FormatProfileFor(test.plan)}
			got := builder.resolveWorldSpeechStrategy(0, &test.phone, test.plan.SingleCV)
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
	envelope := CVVCPreBoundaryEnvelope(OpenUtauEnvelopeFromTiming(plan.Unit{DurationMS: 120}, timing), timing)
	if !slices.IsSortedFunc(envelope, func(a, b EnvelopePoint) int { return cmp.Compare(a.XMS, b.XMS) }) || envelope[4].XMS != 0 {
		t.Fatalf("envelope = %+v", envelope)
	}
}

func TestPhoneLevelsStartStopsAfterTheClosure(t *testing.T) {
	p := &plan.Plan{
		Units:        []plan.Unit{{Role: "mora"}, {Role: "mora", NoteStartMS: 100, ClosureMS: 30}},
		PhoneTimings: []plan.PhoneTiming{{Symbol: "a", Role: "nucleus", DurationMS: 130, LevelDB: -10}},
	}
	phrase := &RenderPhrase{Phones: []RenderPhone{{Volume: 100}, {NoteStartMS: 130, Volume: 100}}}
	if levels := phoneLevels(p, phrase); len(levels) != 1 || levels[0].EndMS != 130 {
		t.Fatalf("levels = %+v", levels)
	}
}

func TestSingleCVVowelJoinAfterPause(t *testing.T) {
	p := &plan.Plan{Phonemizer: linguistics.PhonemizerJapanese, SingleCV: true,
		Morae: []linguistics.Mora{{Vowel: "a"}, {Pause: true}, {Vowel: "i"}, {Vowel: "u"}},
		Units: []plan.Unit{{Role: "mora"}, {Role: "mora", Position: 2}, {Role: "mora", Position: 3}}}
	builder := worldPlanner{plan: p, timing: &WorldPhrase{RenderPhrase: &RenderPhrase{}, Processing: make([]WorldPhone, 3)}, format: FormatProfileFor(p)}
	phone := &RenderPhone{Timing: EffectiveTiming{PreutteranceMS: 20}}
	for i, want := range []float64{0, 0, 20} {
		if got := builder.speechTiming(i, phone, worldSpeechStrategy{singleCV: true}).TargetJoinMS; got != want {
			t.Fatalf("unit %d joins at %v, want %v", i, got, want)
		}
	}
}
