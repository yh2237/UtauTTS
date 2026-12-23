package tts

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/openjtalk"
	"github.com/yh2237/UtauTTS/internal/oto"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/prosody"
	"github.com/yh2237/UtauTTS/internal/render"
	"github.com/yh2237/UtauTTS/internal/voicebank"
	"github.com/yh2237/UtauTTS/internal/wavfile"
	"github.com/yh2237/audiodsp/wav"
)

func TestMoraTimings(t *testing.T) {
	t.Run("ignores coda and transition units", testMoraTimingsIgnoreCodaAndTransitionUnits)
	t.Run("includes missing pauses", testMoraTimingsIncludePausesMissingFromPlanUnits)
	t.Run("distributes trailing pauses", testMoraTimingsDistributeConsecutiveTrailingPauses)
	t.Run("keeps the length of split morae", testMoraTimingsKeepSplitMoraLength)
}

func testMoraTimingsKeepSplitMoraLength(t *testing.T) {
	morae := []linguistics.Mora{{Text: "d ih d"}, {Text: "y uw"}}
	p := &plan.Plan{DurationMS: 300, Units: []plan.Unit{
		{Position: 0, Role: "mora", NoteStartMS: 0, DurationMS: 80},
		{Position: 0, Role: "ending", NoteStartMS: 80, DurationMS: 60},
		{Position: 1, Role: "transition", NoteStartMS: 140, DurationMS: 40},
		{Position: 1, Role: "mora", NoteStartMS: 180, DurationMS: 120},
	}, PhoneTimings: []plan.PhoneTiming{
		{Position: 0, StartMS: 0, DurationMS: 40}, {Position: 0, StartMS: 40, DurationMS: 90}, {Position: 0, StartMS: 130, DurationMS: 50},
		{Position: 1, StartMS: 180, DurationMS: 30}, {Position: 1, StartMS: 210, DurationMS: 90},
	}}
	want := []prosody.MoraTiming{{StartMS: 0, DurationMS: 180}, {StartMS: 180, DurationMS: 120}}
	if got := moraTimings(morae, p); !reflect.DeepEqual(got, want) {
		t.Fatalf("timings=%v want=%v", got, want)
	}
}

func testMoraTimingsIgnoreCodaAndTransitionUnits(t *testing.T) {
	morae := []linguistics.Mora{{Text: "test"}, {Pause: true}, {Text: "a"}}
	p := &plan.Plan{DurationMS: 400, Units: []plan.Unit{
		{Position: 0, Role: "mora", NoteStartMS: 0, DurationMS: 200},
		{Position: 0, Role: "ending", NoteStartMS: 150, DurationMS: 25},
		{Position: 0, Role: "ending", NoteStartMS: 175, DurationMS: 25},
		{Position: 2, Role: "transition", NoteStartMS: 300, DurationMS: 30},
		{Position: 2, Role: "mora", NoteStartMS: 300, DurationMS: 100},
	}}
	got := moraTimings(morae, p)
	want := []prosody.MoraTiming{{StartMS: 0, DurationMS: 200}, {StartMS: 200, DurationMS: 100}, {StartMS: 300, DurationMS: 100}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("timings=%v want=%v", got, want)
	}
}

func TestSynthesizeHonorsCanceledContextBeforeLoadingInputs(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Synthesize(Config{Context: ctx, VoicebankPath: filepath.Join(t.TempDir(), "missing")})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
}

func TestAnalyzeResolvesPronunciationWithoutLoadingProsodyModel(t *testing.T) {
	preview, err := Analyze(Config{
		Reading:          "コンニチハ",
		Language:         linguistics.LanguageJapanese,
		Phonemizer:       linguistics.PhonemizerJapanese,
		ProsodyModelPath: filepath.Join(t.TempDir(), "missing-model.json"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if preview.Reading != "コンニチハ" || len(preview.Morae) != 5 {
		t.Fatalf("analysis = %#v", preview)
	}
	if len(preview.Features) != 0 || len(preview.MoraDurationsMS) != 0 || len(preview.PitchPoints) != 0 {
		t.Fatalf("analysis unexpectedly predicted prosody: %#v", preview)
	}
}

func TestAliasProfilesBundleSelectionAndTimingSettings(t *testing.T) {
	automatic := Config{AliasPolicy: voicebank.AliasPolicyAuto}
	applyAliasProfileForLanguage(nil, &automatic, "")
	if automatic.AliasPolicy != voicebank.AliasPolicyAuto || automatic.CVVCTiming != render.CVVCTimingSequential {
		t.Fatalf("automatic profile = %+v", automatic)
	}

	enhanced := Config{AliasPolicy: voicebank.AliasPolicyEnhanced}
	applyAliasProfileForLanguage(nil, &enhanced, "")
	if enhanced.AliasPolicy != voicebank.AliasPolicyCVVCPrefer || enhanced.CVVCTiming != render.CVVCTimingSequential || enhanced.CVVCTransitionGain != 0.35 || enhanced.CVVCPreBoundaryFade {
		t.Fatalf("enhanced profile = %+v", enhanced)
	}

	preferred := Config{AliasPolicy: voicebank.AliasPolicyCVVCPrefer}
	applyAliasProfileForLanguage(nil, &preferred, "")
	if preferred.AliasPolicy != voicebank.AliasPolicyCVVCPrefer || preferred.CVVCTransitionGain != 0.35 {
		t.Fatalf("cvvc-prefer profile = %+v", preferred)
	}

	entries := map[string][]oto.Entry{}
	for _, vowel := range []string{"a", "i", "u", "e", "o", "n"} {
		for _, consonant := range []string{"k", "s", "t", "h"} {
			entries[vowel+" "+consonant] = nil
		}
	}
	cvvcBank := &voicebank.Bank{Entries: entries}
	if !cvvcBank.RecommendCVVCEnhanced() {
		t.Fatal("test bank was not recognized as CVVC")
	}
	english := Config{AliasPolicy: voicebank.AliasPolicyAuto}
	if err := applyAliasProfileForLanguage(cvvcBank, &english, "en"); err != nil {
		t.Fatal(err)
	}
	if english.AliasPolicy != voicebank.AliasPolicyAuto || english.CVVCTransitionGain != 1 {
		t.Fatalf("English auto profile = %+v", english)
	}
	japanese := Config{AliasPolicy: voicebank.AliasPolicyAuto}
	if err := applyAliasProfileForLanguage(cvvcBank, &japanese, "ja"); err != nil {
		t.Fatal(err)
	}
	if japanese.AliasPolicy != voicebank.AliasPolicyCVVCPrefer || japanese.CVVCTransitionGain != 0.35 {
		t.Fatalf("Japanese auto profile = %+v", japanese)
	}

	muted := Config{AliasPolicy: voicebank.AliasPolicyEnhanced, CVVCTransitionGainSet: true, CVVCPreBoundaryFade: true}
	if err := applyAliasProfileForLanguage(nil, &muted, ""); err != nil || muted.CVVCTransitionGain != 0 || !muted.CVVCPreBoundaryFade {
		t.Fatalf("explicit CVVC settings: %+v, %v", muted, err)
	}
	invalid := Config{AliasPolicy: voicebank.AliasPolicyEnhanced, CVVCTransitionGain: 2}
	if applyAliasProfileForLanguage(nil, &invalid, "") == nil {
		t.Fatal("invalid gain accepted")
	}
	expert := Config{AliasPolicy: voicebank.AliasPolicyVCVPrefer, CVVCTiming: render.CVVCTimingSequential, CVVCTransitionGain: 0.6}
	applyAliasProfileForLanguage(nil, &expert, "")
	if expert.AliasPolicy != voicebank.AliasPolicyVCVPrefer || expert.CVVCTiming != render.CVVCTimingSequential || expert.CVVCTransitionGain != 0.6 {
		t.Fatalf("expert settings were overwritten: %+v", expert)
	}
}

func testMoraTimingsIncludePausesMissingFromPlanUnits(t *testing.T) {
	morae := []linguistics.Mora{{Text: "a"}, {Pause: true}, {Text: "i"}}
	p := &plan.Plan{DurationMS: 380, Units: []plan.Unit{
		{Position: 0, NoteStartMS: 0, DurationMS: 100},
		{Position: 2, NoteStartMS: 280, DurationMS: 100},
	}}
	got := moraTimings(morae, p)
	if len(got) != 3 || got[0].DurationMS != 100 || got[1].StartMS != 100 || got[1].DurationMS != 180 || got[2].StartMS != 280 {
		t.Fatalf("timings=%+v", got)
	}
}

func TestMergeManualPitchCurve(t *testing.T) {
	t.Run("adds to learned curve", testMergeManualPitchCurveAddsToLearnedCurve)
	t.Run("replaces learned curve", testMergeManualPitchCurveCanReplaceLearnedCurve)
	t.Run("constrains only the manual edit", testManualPitchConstraintKeepsLearnedFall)
	t.Run("keeps a mora-level fall edit", testManualPitchConstraintKeepsMoraFall)
}

func TestResolveManualPitchCombinesLayersBeforeConstraining(t *testing.T) {
	for _, step := range []float64{5, 10} {
		manual := &prosody.ManualPitchFile{Version: 1, Reading: "ア", Mode: "frames", FrameMS: step,
			Points: []prosody.ManualPitchPoint{{Position: 0, Cents: 100}}, Frames: []float64{0, 25, 0}}
		curve, mode, err := ResolveManualPitchCurve(Config{ManualPitch: manual}, "ア",
			[]linguistics.Mora{{Text: "ア"}}, []prosody.MoraTiming{{DurationMS: 100}}, 100)
		if err != nil || mode != "frames" {
			t.Fatalf("mode=%q error=%v", mode, err)
		}
		values := make([]float64, int(100/step)+1)
		for index := range values {
			values[index] = 100
		}
		values[1] += 25
		want := constrainManualPitchContour(&prosody.PitchContour{FrameMS: step, Cents: values})
		if !reflect.DeepEqual(curve, want) {
			t.Fatalf("step=%g combined curve=%v, want=%v", step, curve, want)
		}
		base := &render.PitchCurve{FrameMS: 10, Cents: []float64{50, 50}}
		merged := mergeManualPitchCurve(base, curve, mode)
		for index, cents := range merged.Cents {
			if cents != want.Cents[index]+50 {
				t.Fatalf("step=%g frame=%d got=%g want=%g", step, index, cents, want.Cents[index]+50)
			}
		}
	}
}

func testManualPitchConstraintKeepsLearnedFall(t *testing.T) {
	base := &render.PitchCurve{FrameMS: 10, Cents: make([]float64, 20)}
	for index := 15; index < len(base.Cents); index++ {
		base.Cents[index] = -200
	}
	manual := &prosody.PitchContour{FrameMS: 10, Cents: make([]float64, 20)}
	manual.Cents[0] = 40
	got := mergeManualPitchCurve(base, constrainManualPitchContour(manual), "offset")
	if drop := got.Cents[14] - got.Cents[15]; math.Abs(drop-200) > 1e-6 {
		t.Fatalf("learned fall = %.2f cents, want 200", drop)
	}
	manual.Cents[0] = 400
	if got := constrainManualPitchContour(manual); got.Cents[0]-got.Cents[1] > 50+1e-9 {
		t.Fatalf("manual edit step = %.2f cents per 10ms, want at most 50", got.Cents[0]-got.Cents[1])
	}
}

func testManualPitchConstraintKeepsMoraFall(t *testing.T) {
	// モーラ中心間を直線補間した手動編集。
	manual := &prosody.PitchContour{FrameMS: 10, Cents: make([]float64, 49)}
	for index := range manual.Cents {
		switch {
		case index <= 12:
			manual.Cents[index] = 150 * float64(index) / 12
		case index <= 24:
			manual.Cents[index] = 150 - 300*float64(index-12)/12
		default:
			manual.Cents[index] = -150 + 150*float64(index-24)/24
		}
	}
	got := constrainManualPitchContour(manual)
	if got.Cents[12] < 120 || got.Cents[24] > -120 {
		t.Fatalf("fall edit = %+.0f → %+.0f cents, want about +150 → -150", got.Cents[12], got.Cents[24])
	}
}

func testMergeManualPitchCurveAddsToLearnedCurve(t *testing.T) {
	base := &render.PitchCurve{FrameMS: 20, Cents: []float64{10, 30, 50}}
	manual := &prosody.PitchContour{FrameMS: 10, Cents: []float64{0, 10, 20, 30, 40}}
	got := mergeManualPitchCurve(base, manual, "offset")
	want := []float64{10, 30, 50, 70, 90}
	for index, value := range want {
		if math.Abs(got.Cents[index]-value) > 1e-9 {
			t.Fatalf("merged[%d] = %.2f, want %.2f", index, got.Cents[index], value)
		}
	}
}

func testMergeManualPitchCurveCanReplaceLearnedCurve(t *testing.T) {
	base := &render.PitchCurve{FrameMS: 10, Cents: []float64{100, 100}}
	manual := &prosody.PitchContour{FrameMS: 10, Cents: []float64{0, -20}}
	got := mergeManualPitchCurve(base, manual, "replace")
	if got.Cents[0] != 0 || got.Cents[1] != -20 {
		t.Fatalf("replacement curve = %#v", got.Cents)
	}
}

func TestScaleAutomaticPitchCurve(t *testing.T) {
	base := &render.PitchCurve{FrameMS: 10, Cents: []float64{20, -40}}
	if got := scaleAutomaticPitchCurve(base, 0); got != nil {
		t.Fatal("zero intonation strength kept the automatic curve")
	}
	if got := scaleAutomaticPitchCurve(base, 1); !reflect.DeepEqual(got.Cents, base.Cents) {
		t.Fatalf("normal intonation strength changed the curve: %#v", got)
	}
	if got := scaleAutomaticPitchCurve(base, 2); !reflect.DeepEqual(got.Cents, []float64{40, -80}) {
		t.Fatalf("amplified curve = %#v", got)
	}
	if !reflect.DeepEqual(base.Cents, []float64{20, -40}) {
		t.Fatal("amplifying the curve mutated the source")
	}

	// 強さ2を超えると、小さな動きはそのまま、大きな動きだけを伸ばす。
	wide := &render.PitchCurve{FrameMS: 10, Cents: []float64{2, -2, 150, -150}}
	two := scaleAutomaticPitchCurve(wide, 2)
	four := scaleAutomaticPitchCurve(wide, 4)
	if math.Abs(four.Cents[0]-two.Cents[0]) > 0.01 || math.Abs(four.Cents[1]-two.Cents[1]) > 0.01 {
		t.Fatalf("small movements changed above strength 2: %v -> %v", two.Cents, four.Cents)
	}
	for _, index := range []int{2, 3} {
		ratio := four.Cents[index] / two.Cents[index]
		if ratio < 1.9 || ratio > 2 {
			t.Fatalf("large movement %d was not expanded toward strength 4: ratio %.3f", index, ratio)
		}
	}
	eight := scaleAutomaticPitchCurve(wide, MaxIntonationStrength)
	if eight.Cents[2] <= four.Cents[2] || eight.Cents[2] > two.Cents[2]*MaxIntonationStrength/2 {
		t.Fatalf("maximum strength expansion = %v", eight.Cents)
	}
}

func TestAutomaticPitchCurveKeepsLowSourceIntonationBlend(t *testing.T) {
	cfg := Config{ApplyPitch: true, IntonationStrength: 1}
	if got := rendererIntonationStrength(cfg, &render.PitchCurve{FrameMS: 10, Cents: []float64{0, 20}}); got != automaticSourceIntonationBlend {
		t.Fatalf("renderer intonation strength = %.2f, want %.2f", got, automaticSourceIntonationBlend)
	}
	if got := rendererIntonationStrength(cfg, nil); got != 1 {
		t.Fatalf("source intonation strength = %.2f, want 1", got)
	}
	if got := rendererIntonationStrength(Config{ApplyPitch: false, IntonationStrength: 1}, &render.PitchCurve{FrameMS: 10, Cents: []float64{0, 20}}); got != 0 {
		t.Fatalf("disabled pitch renderer intonation strength = %.2f, want 0", got)
	}
}

func TestPredictProsodyDoesNotRenderAudio(t *testing.T) {
	features := []prosody.FeatureFrame{{"marker": 1}, {"marker": 2}, {"marker": 3}}
	preview, err := PredictProsody(Config{
		Method:          MethodWaveformSynthesis,
		Reading:         "あいう",
		ProsodyFeatures: features,
		MoraDurationMS:  100,
		PauseDurationMS: 180,
		ApplyPitch:      false,
	})
	if err != nil {
		t.Fatal(err)
	}
	if preview.Reading != "あいう" || len(preview.Morae) != 3 {
		t.Fatalf("unexpected preview reading/morae: %#v", preview)
	}
	if !reflect.DeepEqual(preview.MoraDurationsMS, []float64{100, 100, 100}) {
		t.Fatalf("durations = %#v", preview.MoraDurationsMS)
	}
	if !reflect.DeepEqual(preview.MoraPositionsMS, []float64{50, 150, 250}) {
		t.Fatalf("positions = %#v", preview.MoraPositionsMS)
	}
	if !reflect.DeepEqual(preview.PitchPoints, []float64{0, 0, 0}) {
		t.Fatalf("pitch points = %#v", preview.PitchPoints)
	}
	if !reflect.DeepEqual(preview.Features, features) {
		t.Fatalf("features = %#v", preview.Features)
	}
}

func TestPredictProsodyUsesDefaultPauseDuration(t *testing.T) {
	pause, err := PredictProsody(Config{Method: MethodWaveformSynthesis, Reading: "あ・い"})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for index, mora := range pause.Morae {
		if !mora.Pause {
			continue
		}
		found = true
		if pause.MoraDurationsMS[index] != plan.DefaultPauseDurationMS {
			t.Fatalf("pause duration = %v, want %v", pause.MoraDurationsMS[index], plan.DefaultPauseDurationMS)
		}
	}
	if !found {
		t.Fatal("no pause mora in preview")
	}
}

func TestPredictProsodyAppliesFixedPitchCurve(t *testing.T) {
	curve := &render.PitchCurve{FrameMS: 10, Cents: []float64{100, 100}}
	preview, err := PredictProsody(Config{Method: MethodWaveformSynthesis, Reading: "あ", ApplyPitch: true, PitchCurve: curve})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(preview.PitchPoints, []float64{100}) || preview.FramePitchCurve == nil || preview.FramePitchCurve == curve {
		t.Fatalf("preview curve = %+v, points = %v", preview.FramePitchCurve, preview.PitchPoints)
	}
}

func testSynthesisBank(t *testing.T, aliases ...string) string {
	t.Helper()
	root := t.TempDir()
	samples := make([]int16, 8000)
	for index := range samples {
		samples[index] = int16(3000 * math.Sin(2*math.Pi*220*float64(index)/16000))
	}
	if err := wavfile.Write(filepath.Join(root, "source.wav"), &wav.PCM{SampleRate: 16000, Channels: 1, Data: samples}); err != nil {
		t.Fatal(err)
	}
	var oto strings.Builder
	for _, alias := range aliases {
		oto.WriteString("source.wav=" + alias + ",0,100,0,50,10\n")
	}
	if err := os.WriteFile(filepath.Join(root, "oto.ini"), []byte(oto.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestPreviewAndSynthesisShareCanonicalMoraDefault(t *testing.T) {
	root := testSynthesisBank(t, "あ", "か")
	preview, err := PredictProsody(Config{Method: MethodWaveformSynthesis, VoicebankPath: root, Reading: "あか"})
	if err != nil {
		t.Fatal(err)
	}
	result, err := Synthesize(Config{Method: MethodWaveformSynthesis, VoicebankPath: root, Reading: "あか"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(preview.MoraDurationsMS, result.MoraDurationsMS) {
		t.Fatalf("preview %v != synthesis %v", preview.MoraDurationsMS, result.MoraDurationsMS)
	}
	for index, duration := range result.MoraDurationsMS {
		if duration != plan.DefaultMoraDurationMS {
			t.Fatalf("mora %d = %v, want %v", index, duration, plan.DefaultMoraDurationMS)
		}
	}
}

func TestSynthesizePitchOverrideDoesNotChangeCachedProsody(t *testing.T) {
	ClearCaches()
	t.Cleanup(ClearCaches)
	cfg := Config{Method: MethodWaveformSynthesis, VoicebankPath: testSynthesisBank(t, "あ", "か"), Reading: "あか",
		PitchFactors: []float64{1.1, 0.9}}
	overridden, err := Synthesize(cfg)
	if err != nil {
		t.Fatal(err)
	}
	cfg.PitchFactors = nil
	automatic, err := Synthesize(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for index, want := range []float64{1.1, 0.9} {
		if overridden.Plan.Units[index].PitchFactor != want {
			t.Fatalf("override %d = %g, want %g", index, overridden.Plan.Units[index].PitchFactor, want)
		}
		if got := automatic.Plan.Units[index].PitchFactor; got != 1 {
			t.Fatalf("cached automatic pitch %d = %g, want 1", index, got)
		}
	}
}

func testMoraTimingsDistributeConsecutiveTrailingPauses(t *testing.T) {
	morae := []linguistics.Mora{{Text: "a"}, {Pause: true}, {Pause: true}}
	p := &plan.Plan{DurationMS: 300, Units: []plan.Unit{{Position: 0, NoteStartMS: 0, DurationMS: 100}}}
	got := moraTimings(morae, p)
	if got[1].DurationMS != 100 || got[2].StartMS != 200 || got[2].DurationMS != 100 {
		t.Fatalf("timings=%+v", got)
	}
}

func TestPitchProcessingConfiguration(t *testing.T) {
	t.Run("external factors", testExternalPitchFactorsDoNotImplicitlyEnableWaveformPitchProcessing)
	t.Run("model contour switch", testPitchProcessingSwitchControlsModelFrameContour)
}

func testExternalPitchFactorsDoNotImplicitlyEnableWaveformPitchProcessing(t *testing.T) {
	if applyPitchEnabled(Config{PitchFactors: []float64{1.02}}) {
		t.Fatal("external pitch targets implicitly enabled waveform pitch processing")
	}
	if !applyPitchEnabled(Config{PitchFactors: []float64{1.02}, ApplyPitch: true}) {
		t.Fatal("explicit ApplyPitch did not enable waveform pitch processing")
	}
	if !applyPitchEnabled(Config{ProsodyPitchOnly: true}) {
		t.Fatal("ProsodyPitchOnly did not enable pitch processing")
	}
}

func testPitchProcessingSwitchControlsModelFrameContour(t *testing.T) {
	model := &prosody.Model{FramePitch: &prosody.FramePitchModel{}}
	if shouldPredictFrameContour(Config{}, model) {
		t.Fatal("model frame contour was enabled while pitch processing was off")
	}
	if !shouldPredictFrameContour(Config{ApplyPitch: true}, model) {
		t.Fatal("model frame contour was disabled while pitch processing was on")
	}
	if got := effectiveIntonationStrength(Config{IntonationStrength: 0.5}); got != 0 {
		t.Fatalf("disabled pitch processing kept intonation strength %.2f", got)
	}
	if got := effectiveIntonationStrength(Config{ApplyPitch: true, IntonationStrength: 0.5}); got != 0.5 {
		t.Fatalf("enabled pitch processing changed intonation strength to %.2f", got)
	}
}

func TestAlignRuntimeProsodyFeatures(t *testing.T) {
	t.Run("alternate pronunciations", testAlignRuntimeProsodyFeaturesAcceptsAlternatePronunciations)
	t.Run("long vowel notation", testAlignRuntimeProsodyFeaturesAcceptsLongVowelNotation)
	t.Run("fills missing mora", testAlignRuntimeProsodyFeaturesFillsMissingGoMora)
	t.Run("skips extra OpenJTalk mora", testAlignRuntimeProsodyFeaturesSkipsExtraOpenJTalkMorae)
}

func testAlignRuntimeProsodyFeaturesAcceptsAlternatePronunciations(t *testing.T) {
	morae := []linguistics.Mora{
		{Text: "\u3044", Vowel: "i"},
		{Text: "\u304b", Vowel: "a"},
		{Text: "\u308a", Vowel: "i"},
	}
	analysis := &openjtalk.Analysis{
		Morae: []string{"\u304a", "\u3053", "\u308a"},
		Features: []map[string]float64{
			{"source": 0},
			{"source": 1},
			{"source": 2},
		},
	}
	aligned, err := alignRuntimeProsodyFeatures(morae, analysis)
	if err != nil {
		t.Fatal(err)
	}
	for index, source := range []float64{0, 1, 2} {
		if aligned[index]["source"] != source {
			t.Fatalf("aligned[%d] = %#v, want source %.0f", index, aligned[index], source)
		}
	}
}

func testAlignRuntimeProsodyFeaturesAcceptsLongVowelNotation(t *testing.T) {
	morae := []linguistics.Mora{{Text: "\u305b", Vowel: "e"}, {Text: "\u3044", Vowel: "i"}, {Text: "\u3044", Vowel: "i"}}
	analysis := &openjtalk.Analysis{
		Morae:    []string{"\u305b", "\u30fc", "\u3044"},
		Features: []map[string]float64{{"source": 0}, {"source": 1}, {"source": 2}},
	}
	aligned, err := alignRuntimeProsodyFeatures(morae, analysis)
	if err != nil {
		t.Fatalf("long vowel notation was rejected: %v", err)
	}
	if aligned[1]["source"] != 1 {
		t.Fatalf("aligned long vowel feature = %#v", aligned[1])
	}
}

func testAlignRuntimeProsodyFeaturesFillsMissingGoMora(t *testing.T) {
	morae := []linguistics.Mora{{Text: "こ"}, {Text: "れ"}, {Text: "い"}}
	analysis := &openjtalk.Analysis{
		Morae:    []string{"こ", "れ"},
		Features: []map[string]float64{{"source": 0}, {"source": 1}},
	}
	aligned, err := alignRuntimeProsodyFeatures(morae, analysis)
	if err != nil {
		t.Fatal(err)
	}
	if len(aligned) != len(morae) || aligned[2]["source"] != 1 {
		t.Fatalf("aligned features = %#v", aligned)
	}
}

func testAlignRuntimeProsodyFeaturesSkipsExtraOpenJTalkMorae(t *testing.T) {
	morae := []linguistics.Mora{{Text: "\u3053"}, {Text: "\u3044"}}
	analysis := &openjtalk.Analysis{
		Morae: []string{"\u3053", "\u304f", "\u3089", "\u3044"},
		Features: []map[string]float64{
			{"source": 0},
			{"source": 1},
			{"source": 2},
			{"source": 3},
		},
	}
	aligned, err := alignRuntimeProsodyFeatures(morae, analysis)
	if err != nil {
		t.Fatal(err)
	}
	if len(aligned) != 2 || aligned[0]["source"] != 0 || aligned[1]["source"] != 3 {
		t.Fatalf("aligned features = %#v", aligned)
	}
}

func TestReadingConversionReportsOpenJTalkError(t *testing.T) {
	_, err := resolvePronunciation(Config{
		Language: linguistics.LanguageJapanese, Text: "2024年です。",
		OpenJTalkPath: filepath.Join(t.TempDir(), "missing-helper"),
	})
	if err == nil {
		t.Fatal("text without Open JTalk was silently accepted")
	}
	if !strings.Contains(err.Error(), "convert text to reading") || !strings.Contains(err.Error(), "Open JTalk") {
		t.Fatalf("error missing context: %v", err)
	}
}

func TestVoicebankCacheInvalidatedByClearCaches(t *testing.T) {
	bankDir := t.TempDir()
	if err := os.MkdirAll(bankDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bankDir, "oto.ini"), []byte("a.wav=あ,0,0,0,0,0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	first, err := loadVoicebankCachedContext(nil, bankDir)
	if err != nil {
		t.Fatal(err)
	}
	second, err := loadVoicebankCachedContext(nil, bankDir)
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatal("voicebank was loaded more than once")
	}
	ClearCaches()
	third, err := loadVoicebankCachedContext(nil, bankDir)
	if err != nil {
		t.Fatal(err)
	}
	if first == third {
		t.Fatal("voicebank cache survived ClearCaches")
	}
}

func TestSynthesizePropagatesAliasPolicyIntoPlan(t *testing.T) {
	root := testSynthesisBank(t, "- あ", "a か", "あ", "か")
	result, err := Synthesize(Config{
		Method:        MethodWaveformSynthesis,
		VoicebankPath: root, Reading: "あか", MoraDurationMS: 100,
		AliasPolicy: voicebank.AliasPolicyCVOnly,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Plan.AliasPolicy != string(voicebank.AliasPolicyCVOnly) || len(result.Plan.Units) != 2 {
		t.Fatalf("plan policy/units = %#v", result.Plan)
	}
	for _, unit := range result.Plan.Units {
		if unit.AliasKind != string(voicebank.AliasCV) {
			t.Fatalf("cv-only unit = %#v", unit)
		}
	}
	if result.RenderReport == nil || result.Plan.LeadingMarginMS != 0 {
		t.Fatalf("selection plan retained renderer diagnostics: report=%#v plan=%#v", result.RenderReport, result.Plan)
	}
	if result.RenderedPlan() == nil {
		t.Fatal("rendered plan is missing")
	}
}

func TestSynthesizeUsesCVVCTransitionInAutoMode(t *testing.T) {
	root := testSynthesisBank(t, "あ", "か", "a k")
	result, err := Synthesize(Config{Method: MethodWaveformSynthesis, VoicebankPath: root, Reading: "あか", MoraDurationMS: 100})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Plan.Units) != 3 || result.Plan.Units[1].Role != "transition" || result.Plan.Units[1].Alias != "a k" {
		t.Fatalf("CVVC plan = %#v", result.Plan.Units)
	}
	if len(result.MoraDurationsMS) != 2 || result.MoraDurationsMS[0] != 100 || result.MoraDurationsMS[1] != 100 {
		t.Fatalf("mora timings = %#v", result.MoraDurationsMS)
	}
}
