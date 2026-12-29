package label

import (
	"strings"
	"testing"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/render"
)

func rendered(p *plan.Plan, leadingMS float64, preutterancesMS ...float64) *render.RenderedPlan {
	report := render.Report{LeadingMarginMS: leadingMS}
	for _, preutteranceMS := range preutterancesMS {
		report.Units = append(report.Units, render.UnitReport{EffectivePreutteranceMS: preutteranceMS})
	}
	return report.Rendered(p)
}

func TestHTSUsesLeadingMarginAndEffectivePreutterance(t *testing.T) {
	p := &plan.Plan{
		Reading: "こんにちは。", DurationMS: 680,
		Units: []plan.Unit{
			{Position: 0, Role: "mora", Mora: "こ", NoteStartMS: 0, DurationMS: 100},
			{Position: 1, Role: "mora", Mora: "ん", NoteStartMS: 100, DurationMS: 90},
			{Position: 2, Role: "mora", Mora: "に", NoteStartMS: 190, DurationMS: 100},
			{Position: 3, Role: "mora", Mora: "ち", NoteStartMS: 290, DurationMS: 100},
			{Position: 4, Role: "mora", Mora: "は", NoteStartMS: 390, DurationMS: 100},
		},
	}
	got, err := HTS(nil, rendered(p, 60, 60, 0, 40, 35, 45), []float64{100, 90, 100, 100, 100, 180}, 830)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"0 600000 k", "600000 1600000 o", "1600000 2100000 N",
		"2100000 2500000 n", "2500000 3150000 i", "5500000 7300000 pau",
		"7300000 8300000 sil",
	} {
		if !strings.Contains(got, want+"\n") {
			t.Fatalf("label missing %q:\n%s", want, got)
		}
	}
}

func TestHTSKeepsEveryPhoneWhenPreutteranceCoversPreviousMora(t *testing.T) {
	p := &plan.Plan{
		Reading: "さくら",
		Units: []plan.Unit{
			{Position: 0, Role: "mora", Mora: "さ", Alias: "- さ"},
			{Position: 1, Role: "mora", Mora: "く", Alias: "a く"},
			{Position: 2, Role: "mora", Mora: "ら", Alias: "u ら"},
		},
	}
	got, err := HTS(nil, rendered(p, 100, 100, 130, 150), []float64{120, 120, 120}, 460)
	if err != nil {
		t.Fatal(err)
	}
	var phones []string
	for _, line := range strings.Split(strings.TrimSpace(got), "\n") {
		phones = append(phones, strings.Fields(line)[2])
	}
	if strings.Join(phones, " ") != "s a k u r a" {
		t.Fatalf("phones = %v\n%s", phones, got)
	}
}

func TestHTSUsesAnalyzedEnglishUnits(t *testing.T) {
	p := &plan.Plan{
		Reading: "HH AH L OW",
		Morae: []linguistics.Mora{
			{Text: "hV", Consonant: "h", Vowel: "V"},
			{Text: "loU", Consonant: "l", Vowel: "oU"},
		},
		Units: []plan.Unit{
			{Position: 0, Role: "mora"},
			{Position: 1, Role: "mora"},
		},
	}
	got, err := HTS(nil, rendered(p, 20, 20, 20), []float64{100, 100}, 220)
	if err != nil {
		t.Fatal(err)
	}
	for _, phone := range []string{"h", "V", "l", "oU"} {
		if !strings.Contains(got, " "+phone+"\n") {
			t.Fatalf("label missing %q:\n%s", phone, got)
		}
	}
}

func TestHTSRejectsMismatchedMoraDurations(t *testing.T) {
	_, err := HTS(nil, rendered(&plan.Plan{Reading: "あ", Units: []plan.Unit{{Position: 0, Role: "mora"}}}, 0), nil, 100)
	if err == nil {
		t.Fatal("expected mora duration mismatch")
	}
}

func TestHTSLabelsLeadingSilenceBeforeVowel(t *testing.T) {
	p := &plan.Plan{
		Reading: "あ",
		Units:   []plan.Unit{{Position: 0, Role: "mora", Mora: "あ"}},
	}
	got, err := HTS(nil, rendered(p, 40), []float64{100}, 160)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"0 400000 sil", "400000 1400000 a", "1400000 1600000 sil"} {
		if !strings.Contains(got, want+"\n") {
			t.Fatalf("label missing %q:\n%s", want, got)
		}
	}
}
