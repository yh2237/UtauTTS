package tts

import (
	"math"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/prosody"
)

func unifiedProsodyFixture(t *testing.T) (waveformPlan, linguistics.Utterance) {
	t.Helper()
	model, err := prosody.LoadModel(filepath.Join("..", "..", "models", "frame-intonation-tcn-v12.json"))
	if err != nil {
		t.Fatal(err)
	}
	morae, err := linguistics.ParseKana("あか、さな")
	if err != nil {
		t.Fatal(err)
	}
	features := []prosody.FeatureFrame{
		{"accent_phrase_start": 1, "word_start": 1, "pos=名詞": 1},
		{"accent_phrase_end": 1, "word_end": 1, "pos=名詞": 1},
		{},
		{"accent_phrase_start": 1, "word_start": 1, "pos=名詞": 1},
		{"accent_phrase_end": 1, "word_end": 1, "pos=名詞": 1},
	}
	outline, err := plan.Outline(morae, plan.Config{MoraDurationsMS: []float64{120, 120, 180, 120, 120}})
	if err != nil {
		t.Fatal(err)
	}
	return waveformPlan{
		plan: outline, profile: japaneseProfile{}, prosody: model, features: features,
	}, linguistics.Utterance{Language: "ja", Reading: "あか、さな", Morae: morae}
}

func TestUnifiedProsodyReleaseBaseline(t *testing.T) {
	planned, utterance := unifiedProsodyFixture(t)
	cfg := Config{ApplyPitch: true, IntonationStrength: 4}
	pitch, err := resolveSynthesisPitch(cfg, planned, utterance)
	if err != nil {
		t.Fatal(err)
	}
	applyPredictedEnergy(cfg, planned)
	if pitch.Curve == nil || len(pitch.Curve.Cents) != 66 {
		t.Fatalf("curve = %+v", pitch.Curve)
	}
	const pitchToleranceCents = 1e-3
	for index, want := range map[int]float64{
		0: -24.3187048484798, 12: -94.0890746653095, 24: -32.0509201438498,
		42: -110.294984377673, 54: -111.975455236391, 65: -45.6771028307366,
	} {
		if got := pitch.Curve.Cents[index]; !(math.Abs(got-want) <= pitchToleranceCents) {
			t.Fatalf("cents[%d] = %g, want %g (tolerance %g cents)", index, got, want, pitchToleranceCents)
		}
	}
	for index, want := range []float64{0.753019183, 0.75, 1.3, 1.3} {
		if got := planned.plan.Units[index].EnergyFactor; math.Abs(got-want) > 1e-6 {
			t.Fatalf("energy[%d] = %g, want %g", index, got, want)
		}
	}
	preview, err := PredictProsody(Config{Reading: "あか、さな", ProsodyModel: planned.prosody, ProsodyFeatures: planned.features,
		ApplyPitch: true, IntonationStrength: 4,
		ReleaseSet: true})
	if err != nil {
		t.Fatal(err)
	}
	if preview.FramePitchCurve == nil || len(preview.FramePitchCurve.Cents) != len(pitch.Curve.Cents) {
		t.Fatalf("preview curve = %+v", preview.FramePitchCurve)
	}
	for index, want := range pitch.Curve.Cents {
		if got := preview.FramePitchCurve.Cents[index]; got != want {
			t.Fatalf("preview cents[%d] = %g, synthesis = %g", index, got, want)
		}
	}
	cfg.ProsodyPitchOnly = true
	for index := range planned.plan.Units {
		planned.plan.Units[index].EnergyFactor = 1
	}
	applyPredictedEnergy(cfg, planned)
	for _, unit := range planned.plan.Units {
		if unit.EnergyFactor != 1 {
			t.Fatalf("pitch-only mode changed energy: %g", unit.EnergyFactor)
		}
	}
}

func TestUnifiedProsodyEnergyPreservesExistingEnergyFactor(t *testing.T) {
	planned, _ := unifiedProsodyFixture(t)
	cfg := Config{ApplyPitch: true, IntonationStrength: 4}
	planned.plan.Units[2].EnergyFactor = 0.5
	applyPredictedEnergy(cfg, planned)
	if got := planned.plan.Units[2].EnergyFactor; math.Abs(got-0.65) > 1e-9 {
		t.Fatalf("energy with model = %g, want 0.5 * 1.3", got)
	}
	planned.plan.Units[2].EnergyFactor = 0.5
	planned.prosody = nil
	applyPredictedEnergy(cfg, planned)
	if got := planned.plan.Units[2].EnergyFactor; got != 0.5 {
		t.Fatalf("energy without model = %g, want override preserved", got)
	}
}

func TestUnifiedProsodyIncludesSokuonWithAndWithoutSource(t *testing.T) {
	morae, err := linguistics.ParseKana("あっか")
	if err != nil {
		t.Fatal(err)
	}
	p, err := plan.Outline(morae, plan.Config{MoraDurationMS: 120})
	if err != nil {
		t.Fatal(err)
	}
	outline := japaneseMorae(p, nil)
	for _, silent := range []bool{false, true} {
		synthesis := &plan.Plan{Morae: morae, Units: []plan.Unit{
			{Position: 0, Role: "mora", Mora: "あ", NoteStartMS: 0, DurationMS: 120},
			{Position: 1, Role: "mora", Mora: "っ", Silent: silent, NoteStartMS: 120, DurationMS: 120},
			{Position: 2, Role: "mora", Mora: "か", NoteStartMS: 240, DurationMS: 120},
		}}
		if got := japaneseMorae(synthesis, nil); !reflect.DeepEqual(outline, got) {
			t.Fatalf("silent=%v outline=%+v synthesis=%+v", silent, outline, got)
		}
	}
}

func TestResolveProsodyModelRejectsLanguageMismatch(t *testing.T) {
	japanese := &prosody.Model{ID: "japanese-model", Language: "ja"}
	if model, err := resolveProsodyModelForProfile(Config{ProsodyModel: japanese}, japaneseProfile{}); err != nil || model != japanese {
		t.Fatalf("matching model = %v, %v", model, err)
	}
	if _, err := resolveProsodyModelForProfile(Config{ProsodyModel: japanese}, englishProfile{}); err == nil {
		t.Fatal("Japanese model was silently accepted for English")
	}
	english := &prosody.Model{ID: "english-model", Language: "en"}
	if _, err := resolveProsodyModelForProfile(Config{ProsodyModel: english}, japaneseProfile{}); err == nil {
		t.Fatal("English model was silently accepted for Japanese")
	}
	_, err := englishProfile{}.DefaultPitchCurve(Config{
		Text: "Hello.", IntonationStrength: 4, ProsodyModelPath: "japanese.json",
	}, &plan.Plan{Morae: []linguistics.Mora{{Text: "HH AH L OW", Vowel: "OW"}}, MoraTimings: []prosody.MoraTiming{{DurationMS: 200}}}, 200)
	if err == nil {
		t.Fatal("non-English model path silently fell back to the default English model")
	}
}

func TestUnifiedProsodyPreviewMatchesSynthesisForCVVC(t *testing.T) {
	model, err := prosody.LoadModel(filepath.Join("..", "..", "models", "frame-intonation-tcn-v12.json"))
	if err != nil {
		t.Fatal(err)
	}
	root := testSynthesisBank(t, "あ", "か", "a k", "っ")
	features := []prosody.FeatureFrame{
		{"accent_phrase_start": 1, "word_start": 1, "pos=名詞": 1},
		{"accent_phrase_end": 1, "word_end": 1, "pos=名詞": 1},
		{"accent_phrase_start": 1, "word_start": 1, "pos=名詞": 1},
	}
	cfg := Config{
		VoicebankPath: root, Reading: "あかっ",
		Language: "ja", Tone: "C4", MoraDurationMS: 120, ApplyPitch: true, IntonationStrength: 4,
		ReleaseSet: true, ProsodyModel: model, ProsodyFeatures: features,
	}
	resolved, err := ResolveConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	bank, err := ensureVoicebank(&resolved)
	if err != nil {
		t.Fatal(err)
	}
	utterance, err := resolvePronunciation(resolved)
	if err != nil {
		t.Fatal(err)
	}
	resolved.Phonemizer = utterance.Phonemizer
	if err := applyAliasProfile(bank, &resolved); err != nil {
		t.Fatal(err)
	}
	planned, err := planWaveform(resolved, utterance)
	if err != nil {
		t.Fatal(err)
	}
	hasTransition := false
	for _, unit := range planned.plan.Units {
		if unit.Role == "transition" {
			hasTransition = true
		}
	}
	if !hasTransition {
		t.Fatalf("CVVC plan has no transition: %+v", planned.plan.Units)
	}
	pitch, err := resolveSynthesisPitch(resolved, planned, utterance)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{root, ""} {
		cfg.VoicebankPath = path
		preview, err := PredictProsody(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if pitch.Curve == nil || !reflect.DeepEqual(preview.FramePitchCurve, pitch.Curve) {
			t.Fatalf("preview and synthesis pitch differ for CVVC with bank %q", path)
		}
	}
}
