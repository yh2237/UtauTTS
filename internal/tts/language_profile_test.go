package tts

import (
	"reflect"
	"testing"

	"github.com/yh2237/UtauTTS/internal/g2p"
	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/modelstore"
	"github.com/yh2237/UtauTTS/internal/phonemizer"
	"github.com/yh2237/UtauTTS/internal/plan"
)

func TestLanguageRegistration(t *testing.T) {
	seen := map[string]bool{}
	formats := map[string]bool{}
	for _, language := range linguistics.Languages {
		code := language.Code
		if code == "" || seen[code] || languageProfileFor(code).Language() != code {
			t.Fatalf("invalid profile for %q", code)
		}
		seen[code] = true
		if len(language.AllPhonemizers()) == 0 {
			t.Errorf("no phonemizer for %q", code)
		}
		for _, id := range language.AllPhonemizers() {
			if id == "" || formats[id] {
				t.Errorf("invalid phonemizer ID %q", id)
			}
			formats[id] = true
			lang, format, err := g2p.ResolveLanguage(code, id)
			ph, ok := phonemizer.Lookup(id)
			if err != nil || lang != code || format != id || !ok || ph.Language() != code {
				t.Errorf("inconsistent registration for %s/%s: %v", code, id, err)
			}
		}
	}
	for code, profile := range languageProfiles {
		if !seen[code] || profile.Language() != code {
			t.Errorf("unregistered profile %q", code)
		}
	}
	for _, role := range modelstore.Roles {
		if !seen[role.Language] || role.PhoneProsody && role.Kind != modelstore.KindProsody {
			t.Errorf("invalid model role: %+v", role)
		}
	}
}

func TestJapaneseSharesPhonesAndTimingAcrossFormats(t *testing.T) {
	var kana *plan.Plan
	for _, id := range []string{linguistics.PhonemizerJapanese, linguistics.PhonemizerJapaneseApproximate} {
		cfg := Config{Language: "ja", Phonemizer: id, Reading: "きって、きょーわさんぽ", MoraDurationMS: 110, PauseDurationMS: 180, MoraDurationsMS: []float64{80, 65, 140, 24}}
		u, err := resolvePronunciation(cfg)
		if err != nil {
			t.Fatal(err)
		}
		predicted, err := predictWaveform(cfg, u)
		if err != nil {
			t.Fatal(err)
		}
		p, err := plan.Outline(u.Morae, predicted.timing)
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for i, m := range p.Morae {
			if m.Pause {
				continue
			}
			if m.Language != "ja" || len(m.Phones) == 0 {
				t.Fatalf("%s: missing phones at %d", id, i)
			}
			count += len(m.Phones)
		}
		if len(p.PhoneTimings) != count {
			t.Fatalf("%s: got %d timings for %d phones", id, len(p.PhoneTimings), count)
		}
		if kana == nil {
			kana = p
			continue
		}
		if kana.Placement != plan.PlaceByMora || p.Placement != plan.PlaceByPhoneSpan {
			t.Fatal("expected different recording placements")
		}
		if !reflect.DeepEqual(kana.Morae, p.Morae) || !reflect.DeepEqual(kana.MoraTimings, p.MoraTimings) || !reflect.DeepEqual(kana.PhoneTimings, p.PhoneTimings) {
			t.Fatal("phonemizer changed the linguistic timeline")
		}
	}
}

func TestLanguageWithoutModelsUsesPhoneSpans(t *testing.T) {
	m := linguistics.Mora{Language: "xx", Text: "ma", Consonant: "m", Vowel: "a", Phones: []linguistics.Phone{{Symbol: "m", Role: "onset"}, {Symbol: "a", Role: "nucleus"}}}
	u := linguistics.Utterance{Language: "xx", Phonemizer: "xx-approx", Morae: []linguistics.Mora{m, m}}
	predicted, err := predictWaveform(Config{MoraDurationMS: 100}, u)
	if err != nil {
		t.Fatal(err)
	}
	p, err := plan.Outline(u.Morae, predicted.timing)
	if err != nil {
		t.Fatal(err)
	}
	if !p.PhoneAligned() || len(p.PhoneTimings) != 4 || p.PhoneTimings[0].StartMS >= 0 || p.PhoneTimings[1].StartMS != 0 || p.PhoneTimings[3].StartMS != 100 {
		t.Fatalf("unexpected timeline: %+v", p.PhoneTimings)
	}
}

func TestSinglePhonePlacementKeepsLevelsAndOriginalFixedLength(t *testing.T) {
	cfg := Config{VoicebankPath: testSynthesisBank(t, "- k", "k ae", "ae t", "t -"), Language: "en", Reading: "K AE1 T", Phonemizer: linguistics.PhonemizerEnglish}
	cfg, u, err := prepareSynthesis(cfg)
	if err != nil {
		t.Fatal(err)
	}
	p, err := planWaveform(cfg, u)
	if err != nil {
		t.Fatal(err)
	}
	if p.plan.Placement != plan.PlaceBySinglePhone || len(p.plan.PhoneTimings) != 3 || p.plan.PhoneTimings[0].LevelDB == 0 {
		t.Fatalf("phone timings: %+v", p.plan.PhoneTimings)
	}
	for _, unit := range p.plan.Units {
		if unit.Role == "mora" && unit.SourceFixedMS == nil {
			t.Fatalf("missing source fixed length for %s", unit.Alias)
		}
	}
}
