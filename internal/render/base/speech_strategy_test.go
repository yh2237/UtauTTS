package base

import (
	"testing"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

func TestResolveWorldSpeechStrategy(t *testing.T) {
	profile := &voicebank.SpeechProfile{TransientMS: 40, TransientDurationMS: 10, TransientConfidence: 1, Applied: true}
	releaseProfile := &voicebank.SpeechProfile{ReleaseTransientMS: 30, ReleaseTransientConfidence: 1, Applied: true}
	japaneseStop := func(vcv bool) *plan.Plan {
		aliasKind := "CV"
		if vcv {
			aliasKind = "VCV"
		}
		return &plan.Plan{Language: "ja", Morae: []linguistics.Mora{{Vowel: "a"}, {Consonant: "k", Vowel: "a"}},
			Units: []plan.Unit{{Position: 0, Role: "mora"}, {Position: 1, Role: "mora", AliasKind: aliasKind, SpeechProfile: profile}}}
	}
	cases := []struct {
		name      string
		plan      *plan.Plan
		legacyMix bool
		index     int
		coda      bool
		singleCV  bool
		vcv       bool
		want      worldSpeechStrategy
	}{
		{"japanese CV protected stop", japaneseStop(false), false, 1, false, false, false,
			worldSpeechStrategy{stopProtected: true, preserveStopOnly: true}},
		{"japanese VCV protected stop", japaneseStop(true), false, 1, false, false, true,
			worldSpeechStrategy{stopProtected: true, preserveStopOnly: true}},
		{"legacy japanese E2B stop", japaneseStop(true), true, 1, false, false, true,
			worldSpeechStrategy{stopProtected: true, legacyE2BStop: true}},
		{"stretch adapted mora", &plan.Plan{Language: "ja", Morae: []linguistics.Mora{{Vowel: "a"}},
			Units: []plan.Unit{{Position: 0, Role: "mora", StretchAdapted: true}}}, false, 0, false, false, false,
			worldSpeechStrategy{stretch: true}},
		{"coda release ending", &plan.Plan{Language: "ja", Units: []plan.Unit{
			{Role: "ending", CodaPhones: []string{"d"}, SpeechProfile: releaseProfile}}}, false, 0, true, false, false,
			worldSpeechStrategy{codaRelease: true, stopProtected: true}},
		{"chinese syllable uses utau placement", &plan.Plan{Language: "zh", PhoneTimingSource: "multilingual-speech-score-v1",
			Units: []plan.Unit{{Position: 0, Role: "mora"}}}, false, 0, false, false, false,
			worldSpeechStrategy{}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			builder := worldPlanner{plan: test.plan, legacyMix: test.legacyMix}
			got := builder.resolveWorldSpeechStrategy(test.index, test.coda, test.singleCV, test.vcv)
			if got != test.want {
				t.Fatalf("strategy = %+v, want %+v", got, test.want)
			}
		})
	}
}

func TestDiphthongTimingWithoutPreutterance(t *testing.T) {
	p := &plan.Plan{Phonemizer: linguistics.PhonemizerEnglishCV, Morae: []linguistics.Mora{{Vowel: "ow"}}, Units: []plan.Unit{{Role: "mora", CutoffMS: -500}}}
	builder := worldPlanner{plan: p, timing: &WorldPhrase{Processing: make([]WorldPhone, 1)}}
	envelope := make([]EnvelopePoint, 5)
	envelope[4].XMS = 120
	speech := builder.diphthongTiming(0, &RenderPhone{Envelope: envelope})
	if speech == nil || len(speech.Anchors) != 2 || speech.Anchors[0].TargetMS >= speech.Anchors[1].TargetMS {
		t.Fatalf("timing = %+v", speech)
	}
}
