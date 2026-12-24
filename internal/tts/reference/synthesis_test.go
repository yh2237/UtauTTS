//go:build !js

package reference

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/yh2237/UtauTTS/internal/label"
	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/refspeech"
	"github.com/yh2237/UtauTTS/internal/tts"
)

func TestEnglishMoraTokensAndDurations(t *testing.T) {
	reading := "HH AH0 L OW1 | SP | W ER1 L D | SP"
	pieces := []refspeech.Piece{
		{Symbols: "həlˈO", Part: 0}, {Symbols: ",", Part: 1}, {Symbols: " ", Part: -1},
		{Symbols: "wˈɜɹld", Part: 2}, {Symbols: ".", Part: -1},
	}
	durations := make([]int, 16)
	for i := range durations {
		durations[i] = 2
	}
	timing := refspeech.Timing{Durations: durations, PieceTokens: [][2]int{{1, 6}, {6, 7}, {7, 8}, {8, 14}, {14, 15}}}
	two := []linguistics.Phone{{Symbol: "a"}, {Symbol: "b"}}
	morae := []linguistics.Mora{
		{WordIndex: 0, Phones: two}, {WordIndex: 0, Phones: two}, {Pause: true},
		{WordIndex: 2, Phones: append(two, two...)}, {Pause: true},
	}
	utterance := linguistics.Utterance{Language: linguistics.LanguageEnglish, Reading: reading, Morae: morae}
	tokens := refspeech.NewKokoroProvider(nil, nil, nil).AlignMoraTokens(pieces, timing, utterance)
	if !reflect.DeepEqual(tokens, [][]int{{1, 2, 3}, {4, 5}, {6, 7}, {8, 9, 10, 11, 12, 13}, {14, 15}}) {
		t.Fatalf("tokens = %v", tokens)
	}
	got := referenceMoraDurations(morae, tokens, timing, []float64{0, 0, 0, 250})
	if !reflect.DeepEqual(got, []float64{150, 100, 100, 250, 100}) {
		t.Fatalf("durations = %v", got)
	}
}

func TestReferenceMoraDurationsShareWithEmptyMora(t *testing.T) {
	morae := []linguistics.Mora{
		{WordIndex: 0}, {WordIndex: 0}, {WordIndex: 1}, {Pause: true}, {WordIndex: 2}, {WordIndex: 3},
	}
	timing := refspeech.Timing{Durations: []int{2, 2, 4}}
	tokens := [][]int{{0}, nil, {1}, nil, nil, {2}}
	got := referenceMoraDurations(morae, tokens, timing, nil)
	if !reflect.DeepEqual(got, []float64{25, 25, 50, 0, 0, 100}) {
		t.Fatalf("durations = %v", got)
	}
}

// 音素の指定があるモーラは、その合計がモーラの長さになる。
func TestReferencePlannedDurationsUsesPhonePlanTotal(t *testing.T) {
	morae := []linguistics.Mora{{Phones: []linguistics.Phone{{Symbol: "k", Role: "onset"}, {Symbol: "a", Role: "nucleus"}}}}
	timing := refspeech.Timing{Durations: []int{2, 6}}
	tokens := [][]int{{0, 1}}
	phonePlans := referencePhonePlans(morae, tokens, timing, []float64{250}, nil)
	got := referencePlannedDurations(morae, tokens, timing, []float64{250}, phonePlans, true)
	if len(got) != 1 || math.Abs(got[0]-250) > 1e-6 {
		t.Fatalf("planned durations = %v, want 250", got)
	}
}

func TestReferencePitchOptionsRespectApplyPitch(t *testing.T) {
	manual := func(float64) float64 { return 50 }
	planned := []float64{100}
	unitCents := map[int]float64{0: 1200}
	t.Run("disabled ignores manual and unit pitch", func(t *testing.T) {
		options := refspeech.Options{}
		applyReferencePitch(tts.Config{ApplyPitch: false, IntonationStrength: 4}, &options, manual, true, planned, unitCents)
		if options.PitchScale != 1 || !options.ReplacePitch || options.PitchCents == nil || options.PitchCents(50) != 0 {
			t.Fatalf("disabled pitch options = %+v, cents = %v", options, options.PitchCents(50))
		}
	})
	t.Run("zero strength stays flat but keeps edits", func(t *testing.T) {
		options := refspeech.Options{}
		applyReferencePitch(tts.Config{ApplyPitch: true, IntonationStrength: 0}, &options, manual, false, planned, unitCents)
		if options.PitchScale != 1 || !options.ReplacePitch || options.PitchCents == nil || math.Abs(options.PitchCents(50)-1250) > 1e-9 {
			t.Fatalf("flat pitch options = %+v, cents = %v", options, options.PitchCents(50))
		}
	})
	t.Run("strength scales automatic movement", func(t *testing.T) {
		options := refspeech.Options{}
		applyReferencePitch(tts.Config{ApplyPitch: true, IntonationStrength: 2}, &options, nil, false, planned, nil)
		if options.PitchScale != 0.5 || options.ReplacePitch || options.PitchCents != nil {
			t.Fatalf("scaled pitch options = %+v", options)
		}
	})
}

func TestReferencePauseFloorOnlyWhenStretching(t *testing.T) {
	morae := []linguistics.Mora{{Phones: []linguistics.Phone{{Symbol: "a", Role: "nucleus"}}}, {Pause: true}}
	timing := refspeech.Timing{Durations: []int{4, 2}}
	tokens := [][]int{{0}, {1}}
	if got := referencePlannedDurations(morae, tokens, timing, nil, nil, false); !reflect.DeepEqual(got, []float64{100, 50}) {
		t.Fatalf("durations without stretch = %v", got)
	}
	if got := referencePlannedDurations(morae, tokens, timing, nil, nil, true); !reflect.DeepEqual(got, []float64{100, 150}) {
		t.Fatalf("durations with stretch = %v", got)
	}
}

func TestBuildPhonePlansSplitsConsonantAndVowel(t *testing.T) {
	morae := []linguistics.Mora{
		{Phones: []linguistics.Phone{{Symbol: "k", Role: "onset"}, {Symbol: "a", Role: "nucleus"}, {Symbol: "n", Role: "coda"}}},
		{Pause: true},
	}
	cfg := tts.Config{ConsonantMS: []float64{80, 0}, VowelMS: []float64{160, 0}}
	plans, err := buildPhonePlans(cfg, morae)
	if err != nil {
		t.Fatal(err)
	}
	if plans[0].consonantMS != 80 || plans[0].vowelMS != 160 {
		t.Fatalf("plans = %v", plans)
	}
	if plans[1].consonantMS != 0 || plans[1].vowelMS != 0 {
		t.Fatalf("pause plan = %v", plans[1])
	}
	if _, err := buildPhonePlans(tts.Config{VowelMS: []float64{160, 0}}, morae); err == nil {
		t.Fatal("vowel_ms without consonant_ms was accepted")
	}
}

func TestEnglishPitchCurveStartsAtFirstMoraAndBridgesUnvoiced(t *testing.T) {
	f0 := []float64{0, 0, 200, 0, 0, 400, 0}
	curve := referencePitchCurve(f0, 200, 2*refspeech.F0FrameMS, 1)
	want := []float64{0, 400, 800, 1200, 1200}
	if curve == nil || len(curve.Cents) != len(want) {
		t.Fatalf("curve = %+v", curve)
	}
	for i := range want {
		if math.Abs(curve.Cents[i]-want[i]) > 1e-9 {
			t.Fatalf("cents = %v, want %v", curve.Cents, want)
		}
	}
	if referencePitchCurve([]float64{0, 0}, 200, 0, 1) != nil {
		t.Fatal("unvoiced reference produced a curve")
	}
}

func TestReferenceMoraCentsBridgesUnvoicedMorae(t *testing.T) {
	f0 := []float64{200, 200, 0, 0, 400, 400, 0, 0}
	morae := []linguistics.Mora{{}, {}, {Pause: true}, {}}
	got := referenceMoraCents(f0, 200, 0, morae, []float64{10, 10, 10, 10})
	want := []float64{0, 800, 0, 1200}
	for i := range want {
		if math.Abs(got[i]-want[i]) > 1e-9 {
			t.Fatalf("cents = %v, want %v", got, want)
		}
	}
}

// 片側だけ指定したときは、指定していない側が参照の長さを保つ。
func TestReferencePlanRetainsConsonantAndVowelLabels(t *testing.T) {
	morae := []linguistics.Mora{
		{Text: "か", Consonant: "k", Vowel: "a", Phones: []linguistics.Phone{
			{Symbol: "k", Role: "onset"}, {Symbol: "a", Role: "nucleus"},
		}},
		{Text: "あ", Vowel: "a", Phones: []linguistics.Phone{{Symbol: "a", Role: "nucleus"}}},
	}
	durations := []float64{200, 150}
	phones, timings, preutterances := referencePhoneTimings(morae, durations)
	if len(phones) != 3 || len(timings) != len(morae) || preutterances[0] <= 0 {
		t.Fatalf("phones=%+v timings=%+v preutterances=%v", phones, timings, preutterances)
	}
	p := &plan.Plan{
		Reading: "かあ", Morae: morae, LeadingMarginMS: 40,
		PhoneTimings: phones, MoraTimings: timings,
		Units: []plan.Unit{
			{Position: 0, Role: "mora", Mora: "か", NoteStartMS: 0, DurationMS: 200, EffectivePreutteranceMS: preutterances[0]},
			{Position: 1, Role: "mora", Mora: "あ", NoteStartMS: 200, DurationMS: 150},
		},
	}
	lab, err := label.HTS(p, durations, 410)
	if err != nil {
		t.Fatal(err)
	}
	for _, symbol := range []string{" k\n", " a\n"} {
		if !strings.Contains(lab, symbol) {
			t.Fatalf("label missing %q:\n%s", symbol, lab)
		}
	}
	// 子音は母音と同じ時刻に潰れず、正の長さを持つ。
	lines := strings.Split(strings.TrimSpace(lab), "\n")
	if len(lines) < 4 || !strings.HasSuffix(lines[1], " k") || !strings.HasSuffix(lines[2], " a") {
		t.Fatalf("unexpected label order:\n%s", lab)
	}
}

func TestReferencePhonePlansKeepsUnspecifiedSide(t *testing.T) {
	morae := []linguistics.Mora{{Phones: []linguistics.Phone{{Symbol: "k", Role: "onset"}, {Symbol: "a", Role: "nucleus"}}}}
	timing := refspeech.Timing{Durations: []int{2, 6}}
	tokens := [][]int{{0, 1}}
	plans, err := buildPhonePlans(tts.Config{ConsonantMS: []float64{200}, VowelMS: []float64{0}}, morae)
	if err != nil {
		t.Fatal(err)
	}
	phonePlans := referencePhonePlans(morae, tokens, timing, nil, plans)
	if len(phonePlans[0].phoneDurations) != 2 {
		t.Fatalf("phone durations = %v", phonePlans[0].phoneDurations)
	}
	if math.Abs(phonePlans[0].phoneDurations[0]-200) > 1e-6 {
		t.Fatalf("consonant = %v, want 200", phonePlans[0].phoneDurations[0])
	}
	if math.Abs(phonePlans[0].phoneDurations[1]-150) > 1e-6 {
		t.Fatalf("vowel = %v, want 150", phonePlans[0].phoneDurations[1])
	}
	if math.Abs(phonePlans[0].total-350) > 1e-6 {
		t.Fatalf("total = %v, want 350", phonePlans[0].total)
	}
}
