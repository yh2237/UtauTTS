package base

import (
	"testing"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

func TestLegacyStopPreserveOnlyForReliableJapanese(t *testing.T) {
	p := &plan.Plan{
		Language:   "ja",
		Phonemizer: "ja-kana",
		Morae:      []linguistics.Mora{{Consonant: "k", Vowel: "a"}},
	}
	unit := plan.Unit{Position: 0, Role: "mora", AliasKind: "VCV", SpeechProfile: &voicebank.SpeechProfile{TransientMS: 70, TransientConfidence: .8}}
	if !e2bLegacyStopPreserve(p, unit, true, WorldOptions{}) {
		t.Fatal("reliable stop should get a preserve-only burst in legacy Japanese mix")
	}
	if e2bLegacyStopPreserve(p, unit, false, WorldOptions{}) {
		t.Fatal("preserve-only burst is limited to legacy mix")
	}
	unit.SpeechProfile.TransientConfidence = .6
	if e2bLegacyStopPreserve(p, unit, true, WorldOptions{}) {
		t.Fatal("unreliable transient must not be preserved")
	}
}

func TestWorldStopProtectionProtectsEnglishCodaPlosive(t *testing.T) {
	p := &plan.Plan{
		Language:   "en",
		Phonemizer: "en-delta",
		Morae:      []linguistics.Mora{{Consonant: "m", Vowel: "iy"}},
	}
	profile := &voicebank.SpeechProfile{ReleaseTransientMS: 12, ReleaseTransientConfidence: .27}
	if !worldStopProtection(p, plan.Unit{Position: 0, Role: "ending", CodaPhones: []string{"t"}, SpeechProfile: profile}, WorldOptions{}) {
		t.Fatal("word-final plosive must be protected")
	}
	if worldStopProtection(p, plan.Unit{Position: 0, Role: "ending", CodaPhones: []string{"s"}, SpeechProfile: profile}, WorldOptions{}) {
		t.Fatal("fricative coda must not be protected")
	}
	silent := &voicebank.SpeechProfile{}
	if worldStopProtection(p, plan.Unit{Position: 0, Role: "ending", CodaPhones: []string{"t"}, SpeechProfile: silent}, WorldOptions{}) {
		t.Fatal("unmeasured release must not be protected")
	}
}

func TestWorldGapRepairOnlyAcceptsRepeatedVowelWithoutOnset(t *testing.T) {
	p := &plan.Plan{
		Morae: []linguistics.Mora{{Vowel: "a"}, {Vowel: "a"}, {Consonant: "k", Vowel: "a"}},
		Units: []plan.Unit{
			{Position: 0, Role: "mora"},
			{Position: 1, Role: "mora"},
			{Position: 2, Role: "mora"},
		},
	}
	if !worldGapRepairEligible(p, 1) {
		t.Fatal("repeated vowel boundary should allow gap repair")
	}
	if worldGapRepairEligible(p, 2) {
		t.Fatal("consonant onset boundary must preserve its unvoiced interval")
	}
}

func TestWorldStopProtectionMatrix(t *testing.T) {
	ja := &plan.Plan{Language: "ja", Phonemizer: "ja-kana", Morae: []linguistics.Mora{{Consonant: "k", Vowel: "a"}}}
	en := &plan.Plan{Language: "en", Phonemizer: "en-delta", Morae: []linguistics.Mora{{Consonant: "k", Vowel: "ae"}}}
	reliable := &voicebank.SpeechProfile{TransientMS: 70, TransientConfidence: .8}
	cases := []struct {
		name    string
		plan    *plan.Plan
		unit    plan.Unit
		options WorldOptions
		want    bool
	}{
		{"Japanese VCV without measurement has no burst", ja, plan.Unit{Role: "mora", AliasKind: "VCV"}, WorldOptions{}, false},
		{"English VCV keeps plosive protection", en, plan.Unit{Role: "mora", AliasKind: "VCV", SpeechProfile: reliable}, WorldOptions{}, true},
		{"Japanese CV keeps protection", ja, plan.Unit{Role: "mora", AliasKind: "CV", SpeechProfile: reliable}, WorldOptions{}, true},
		{"uncertain transient is skipped", ja, plan.Unit{Role: "mora", AliasKind: "CV", SpeechProfile: &voicebank.SpeechProfile{TransientMS: 70, TransientConfidence: .2}}, WorldOptions{}, false},
		{"reliable Japanese VCV is protected", ja, plan.Unit{Role: "mora", AliasKind: "VCV", SpeechProfile: reliable}, WorldOptions{}, true},
		{"low confidence Japanese VCV is gated", ja, plan.Unit{Role: "mora", AliasKind: "VCV", SpeechProfile: &voicebank.SpeechProfile{TransientMS: 70, TransientConfidence: .6}}, WorldOptions{}, false},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if got := worldStopProtection(test.plan, test.unit, test.options); got != test.want {
				t.Fatalf("stop protection = %t, want %t", got, test.want)
			}
		})
	}
}
