package openutau

import (
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yh2237/UtauTTS/internal/render/flags"

	"gopkg.in/yaml.v3"
)

func TestToneToMIDI(t *testing.T) {
	cases := []struct {
		tone string
		want int
		err  bool
	}{
		{"C4", 60, false},
		{"B3", 59, false},
		{"F#5", 78, false},
		{"Bb3", 58, false},
		{"60", 60, false},
		{"", 0, true},
		{"H4", 0, true},
	}
	for _, tc := range cases {
		got, err := ToneToMIDI(tc.tone)
		if tc.err {
			if err == nil {
				t.Errorf("ToneToMIDI(%q) expected error, got %d", tc.tone, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ToneToMIDI(%q) unexpected error: %v", tc.tone, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ToneToMIDI(%q) = %d, want %d", tc.tone, got, tc.want)
		}
	}
}

func TestParseUtauTTSProject(t *testing.T) {
	data := []byte(`{
		"format": "utautts-project",
		"format_version": 5,
		"utterances": [{
			"text": "こんにちは",
			"voicebank_id": "足立レイ",
			"tone": "C4",
			"mora_duration_ms": 140,
			"pause_duration_ms": 180,
			"intonation": 0,
			"apply_pitch": false,
			"analysis_cache": {
				"reading": "コンニチワ",
				"morae": [
					{"position": 0, "mora": "こ", "pause": false, "consonant": "k", "vowel": "o"},
					{"position": 1, "mora": "ん", "pause": false, "vowel": "n"},
					{"position": 2, "mora": "に", "pause": false, "vowel": "i"}
				]
			}
		}]
	}`)
	project, err := ParseUtauTTSProject(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(project.Utterances) != 1 {
		t.Fatalf("utterances = %d, want 1", len(project.Utterances))
	}

	if _, err := ParseUtauTTSProject([]byte(`{"format":"other","format_version":1,"utterances":[]}`)); err == nil {
		t.Error("expected error for wrong format")
	}
	if _, err := ParseUtauTTSProject([]byte(`{"format":"utautts-project","format_version":1,"utterances":[{"tone":"H9","analysis_cache":{}}]}`)); err == nil {
		t.Error("expected error for invalid tone")
	}
}

func TestExportUSTX(t *testing.T) {
	project := &UtauTTSProject{
		Format:        utauTTSProjectFormat,
		FormatVersion: 5,
		Utterances: []UtauTTSUtterance{
			{Text: "未解析カード", VoicebankID: "unused-bank", Tone: "C4"},
			{
				Text:              "みなさん、こんにちは",
				VoicebankID:       "足立レイ",
				Tone:              "C4",
				MoraDurationMS:    140,
				PauseDurationMS:   180,
				ManualPitchEdited: true,
				PitchPoints:       []float64{0, 50, -30, 60, -20, 0, 10},
				AnalysisCache: UtauTTSAnalysisCache{
					Reading: "ミナサン、コンニチワ",
					Morae: []UtauTTSMora{
						{Position: 0, Mora: "み", Vowel: "i"},
						{Position: 1, Mora: "な", Vowel: "a"},
						{Position: 2, Mora: "さ", Vowel: "a"},
						{Position: 3, Mora: "ん", Vowel: "n"},
						{Position: 4, Pause: true},
						{Position: 5, Mora: "こ", Vowel: "o"},
						{Position: 6, Mora: "ん", Vowel: "n"},
						{Position: 7, Mora: "に", Vowel: "i"},
						{Position: 8, Mora: "ち", Vowel: "i"},
						{Position: 9, Mora: "は", Vowel: "a"},
					},
				},
			},
			{
				Text:                 "おはよう",
				VoicebankID:          "足立レイver3.5.0",
				Tone:                 "B3",
				MoraDurationMS:       150,
				PauseDurationMS:      200,
				AutomaticPitchPoints: []float64{100, 50, -25},
				AnalysisCache: UtauTTSAnalysisCache{
					Reading: "オハヨー",
					Morae: []UtauTTSMora{
						{Position: 0, Mora: "お", Vowel: "o"},
						{Position: 1, Mora: "は", Vowel: "a"},
						{Position: 2, Mora: "よ", Vowel: "o"},
					},
				},
			},
		},
	}

	data, err := ExportUSTX(project, ExportOptions{ProjectName: "テスト", BPM: 120})
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)

	for _, want := range []string{
		"resolution: 480",
		"bpm: 120",
		"track_name: 足立レイ\n",
		"track_name: 足立レイver3.5.0\n",
		"voice_parts:",
		"phonemizer: OpenUtau.Core.DefaultPhonemizer",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("export missing %q\n%s", want, text)
		}
	}

	var parsed map[string]any
	if err := yaml.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("exported YAML does not parse: %v", err)
	}
	if parsed["ustx_version"] != "0.6" {
		t.Errorf("ustx_version = %v", parsed["ustx_version"])
	}
	parts := parsed["voice_parts"].([]any)
	if len(parts) != 2 {
		t.Fatalf("voice_parts = %d, want 2", len(parts))
	}
	firstPart := parts[0].(map[string]any)
	notes := firstPart["notes"].([]any)
	if len(notes) != 9 {
		t.Fatalf("first part notes = %d, want 9 (pause skipped)", len(notes))
	}
	firstNote := notes[0].(map[string]any)
	if firstNote["lyric"] != "み" || firstNote["tone"] != 60 {
		t.Errorf("first note = %v", firstNote)
	}
	var typed USTXProject
	if err := yaml.Unmarshal(data, &typed); err != nil {
		t.Fatal(err)
	}
	if tones := []int{typed.VoiceParts[1].Notes[0].Tone, typed.VoiceParts[1].Notes[1].Tone, typed.VoiceParts[1].Notes[2].Tone}; tones[0] != 60 || tones[1] != 60 || tones[2] != 59 {
		t.Errorf("tones = %v, want [60 60 59]", tones)
	}
	for index, utterance := range project.Utterances[1:] {
		_, centsAt, err := projectPitch(utterance, nil)
		if err != nil {
			t.Fatal(err)
		}
		assertReconstruction(t, typed.VoiceParts[index].Notes, centsAt, 10.5, 3)
	}

	if pos := firstPart["track_no"]; pos != 0 {
		t.Errorf("first part track_no = %v, want 0", pos)
	}
	secondPart := parts[1].(map[string]any)
	if secondPart["track_no"] != 1 {
		t.Errorf("second part track_no = %v, want 1", secondPart["track_no"])
	}
	last := notes[len(notes)-1].(map[string]any)
	if secondPart["position"].(int) < last["position"].(int)+last["duration"].(int) {
		t.Fatal("utterances on different tracks overlap")
	}
	// 直接出力ではテキストを解析できないため、全件未解析なら失敗する。
	unparsed := &UtauTTSProject{Format: utauTTSProjectFormat, FormatVersion: 5,
		Utterances: []UtauTTSUtterance{{Text: "未解析カード", VoicebankID: "vb", Tone: "C4"}}}
	if _, err := ExportUSTX(unparsed, ExportOptions{}); err == nil {
		t.Fatal("expected error when no utterance has notes")
	}
}

func TestExportUSTXFrameCurveSampling(t *testing.T) {
	project := &UtauTTSProject{
		Format: utauTTSProjectFormat, FormatVersion: 5,
		Utterances: []UtauTTSUtterance{{
			Text: "あい", VoicebankID: "vb", Tone: "C4",
			MoraDurationMS: 100, PauseDurationMS: 200,
			AnalysisCache: UtauTTSAnalysisCache{
				Morae: []UtauTTSMora{
					{Position: 0, Mora: "あ", Vowel: "a"},
					{Position: 1, Mora: "い", Vowel: "i"},
				},
			},
		}},
	}
	// 10ms刻みで「あ」は0〜100msに0→50cent、「い」は100〜200msに50→0cent。
	cents := make([]float64, 21)
	for i := range cents {
		if i <= 10 {
			cents[i] = float64(i) * 5
		} else {
			cents[i] = float64(20-i) * 5
		}
	}
	opts := ExportOptions{Curves: []FrameCurve{{FrameMS: 10, Cents: cents}}}
	data, err := ExportUSTX(project, opts)
	if err != nil {
		t.Fatal(err)
	}
	notes := parseExportedNotes(t, data)
	if len(notes) != 2 {
		t.Fatalf("notes = %d, want 2", len(notes))
	}
	_, centsAt := exportedPitch(t, project.Utterances[0], opts)
	assertReconstruction(t, notes, centsAt, 10.5, 3)
	for index, note := range notes {
		if len(note.Pitch.Data) > 4 {
			t.Fatalf("note %d pitch points = %+v, want the straight line simplified", index, note.Pitch.Data)
		}
	}
}

func TestExportUSTXSequentialSameTrackParts(t *testing.T) {
	project := &UtauTTSProject{
		Format: utauTTSProjectFormat, FormatVersion: 5,
		Utterances: []UtauTTSUtterance{
			{
				Text: "おはよう", VoicebankID: "足立レイ", Tone: "C4",
				MoraDurationMS: 140, PauseDurationMS: 180,
				AnalysisCache: UtauTTSAnalysisCache{
					Morae: []UtauTTSMora{
						{Position: 0, Mora: "お", Vowel: "o"},
						{Position: 1, Mora: "は", Vowel: "a"},
						{Position: 2, Mora: "よ", Vowel: "o"},
					},
				},
			},
			{
				Text: "こんにちは", VoicebankID: "足立レイ", Tone: "C4",
				MoraDurationMS: 140, PauseDurationMS: 180,
				AnalysisCache: UtauTTSAnalysisCache{
					Morae: []UtauTTSMora{
						{Position: 0, Mora: "こ", Vowel: "o"},
						{Position: 1, Mora: "ん", Vowel: "n"},
						{Position: 2, Mora: "に", Vowel: "i"},
						{Position: 3, Mora: "ち", Vowel: "i"},
						{Position: 4, Mora: "は", Vowel: "a"},
					},
				},
			},
		},
	}
	data, err := ExportUSTX(project, ExportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := yaml.Unmarshal(data, &parsed); err != nil {
		t.Fatal(err)
	}
	parts := parsed["voice_parts"].([]any)
	if len(parts) != 2 {
		t.Fatalf("voice_parts = %d, want 2", len(parts))
	}
	first := parts[0].(map[string]any)
	second := parts[1].(map[string]any)
	firstStart := first["position"].(int)
	secondStart := second["position"].(int)
	if first["track_no"] != second["track_no"] {
		t.Fatalf("parts should share one track: %v vs %v", first["track_no"], second["track_no"])
	}
	if secondStart <= firstStart {
		t.Fatalf("second part position %d must follow first part position %d (no overlap)", secondStart, firstStart)
	}
	if secondStart < 480 {
		t.Fatalf("expected at least a one-beat gap, second part starts at %d", secondStart)
	}
}

func TestExportUSTXSkipsReferenceMatching(t *testing.T) {
	utterance := func(text, method string) UtauTTSUtterance {
		return UtauTTSUtterance{
			Text: text, VoicebankID: "bank", Tone: "C4", Method: method,
			MoraDurationMS: 140, PauseDurationMS: 180,
			AnalysisCache: UtauTTSAnalysisCache{Morae: []UtauTTSMora{{Position: 0, Mora: "あ", Vowel: "a"}}},
		}
	}
	project := &UtauTTSProject{
		Format: utauTTSProjectFormat, FormatVersion: 5,
		Utterances: []UtauTTSUtterance{utterance("ref", "reference-matching"), utterance("wave", "waveform-synthesis")},
	}
	data, err := ExportUSTX(project, ExportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var parsed USTXProject
	if err := yaml.Unmarshal(data, &parsed); err != nil {
		t.Fatal(err)
	}
	if len(parsed.VoiceParts) != 1 || parsed.VoiceParts[0].Name != "wave" {
		t.Fatalf("voice parts = %+v, want only the waveform synthesis card", parsed.VoiceParts)
	}

	project.Utterances = project.Utterances[:1]
	if _, err := ExportUSTX(project, ExportOptions{}); err == nil {
		t.Fatal("exporting only reference matching cards succeeded")
	}
}

func TestExportUSTXLongVowelExtension(t *testing.T) {
	project := &UtauTTSProject{
		Format: utauTTSProjectFormat, FormatVersion: 5,
		Utterances: []UtauTTSUtterance{{
			Text: "おはよう", VoicebankID: "vb", Tone: "C4",
			MoraDurationMS: 100, PauseDurationMS: 200,
			AnalysisCache: UtauTTSAnalysisCache{
				Morae: []UtauTTSMora{
					{Position: 0, Mora: "お", Vowel: "o"},
					{Position: 1, Mora: "は", Vowel: "a"},
					{Position: 2, Mora: "よ", Vowel: "o"},
					{Position: 3, Mora: "ー", Vowel: "o"},
					{Position: 4, Mora: "ご", Vowel: "o"},
					{Position: 5, Mora: "ざ", Vowel: "a"},
					{Position: 6, Mora: "い", Vowel: "i"},
					{Position: 7, Mora: "ま", Vowel: "a"},
					{Position: 8, Mora: "す", Vowel: "u"},
				},
			},
		}},
	}
	data, err := ExportUSTX(project, ExportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := yaml.Unmarshal(data, &parsed); err != nil {
		t.Fatal(err)
	}
	notes := parsed["voice_parts"].([]any)[0].(map[string]any)["notes"].([]any)
	lyrics := make([]string, len(notes))
	for i, n := range notes {
		lyrics[i] = n.(map[string]any)["lyric"].(string)
	}
	want := []string{"お", "は", "よ", "+お", "ご", "ざ", "い", "ま", "す"}
	for i := range want {
		if lyrics[i] != want[i] {
			t.Errorf("note %d lyric = %q, want %q (all: %v)", i, lyrics[i], want[i], lyrics)
		}
	}
}

func TestExportUSTXDurationsAndPauses(t *testing.T) {
	project := &UtauTTSProject{
		Format: utauTTSProjectFormat, FormatVersion: 5,
		Utterances: []UtauTTSUtterance{{
			Text: "あ、い", VoicebankID: "vb", Tone: "C4",
			MoraDurationMS: 100, PauseDurationMS: 200,
			ManualMoraDurEdited: true,
			MoraDurationsMS:     []float64{80, 0, 120},
			AnalysisCache: UtauTTSAnalysisCache{
				Morae: []UtauTTSMora{
					{Position: 0, Mora: "あ", Vowel: "a"},
					{Position: 1, Pause: true},
					{Position: 2, Mora: "い", Vowel: "i"},
				},
			},
		}},
	}
	data, err := ExportUSTX(project, ExportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{"position: 0", "duration: 77", "position: 269", "duration: 115"} {
		if !strings.Contains(text, want) {
			t.Errorf("export missing %q\n%s", want, text)
		}
	}
}

func TestExportUSTXUsesAutomaticMoraTiming(t *testing.T) {
	project := &UtauTTSProject{
		Format:        "utautts-project",
		FormatVersion: 5,
		Utterances: []UtauTTSUtterance{{
			Text: "カキ", VoicebankID: "bank", Tone: "C4",
			MoraDurationMS:  140,
			PauseDurationMS: 180,
			// 固定の140msグリッドとは異なる計画上の時間。
			AutomaticMoraDurMS: []float64{100, 120},
			AutomaticMoraPosMS: []float64{0, 130},
			AnalysisCache: UtauTTSAnalysisCache{
				Reading: "カキ",
				Morae: []UtauTTSMora{
					{Position: 0, Mora: "か", Vowel: "a"},
					{Position: 1, Mora: "き", Vowel: "i"},
				},
			},
		}},
	}
	data, err := ExportUSTX(project, ExportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		VoiceParts []struct {
			Notes []struct {
				Position int    `yaml:"position"`
				Duration int    `yaml:"duration"`
				Lyric    string `yaml:"lyric"`
			} `yaml:"notes"`
		} `yaml:"voice_parts"`
	}
	if err := yaml.Unmarshal(data, &parsed); err != nil {
		t.Fatal(err)
	}
	notes := parsed.VoiceParts[0].Notes
	if len(notes) != 2 {
		t.Fatalf("notes = %d, want 2", len(notes))
	}
	ticks := func(ms float64) int {
		return int(math.Round(ms * 480.0 / (60000.0 / 120.0)))
	}
	want := []struct {
		lyric    string
		position int
		duration int
	}{
		{"か", ticks(0), ticks(100)},
		{"き", ticks(130), ticks(120)},
	}
	for index, expectation := range want {
		note := notes[index]
		if note.Lyric != expectation.lyric || note.Position != expectation.position || note.Duration != expectation.duration {
			t.Fatalf("note[%d] = {lyric:%s position:%d duration:%d}, want {lyric:%s position:%d duration:%d}",
				index, note.Lyric, note.Position, note.Duration, expectation.lyric, expectation.position, expectation.duration)
		}
	}
}

func flagEntries(raw string) []flags.Entry {
	return flags.Parse(raw)
}

func intPtr(v int) *int { return &v }

func noteExpressions(t *testing.T, data []byte) (map[string]any, []map[string]float64, []any) {
	t.Helper()
	var parsed map[string]any
	if err := yaml.Unmarshal(data, &parsed); err != nil {
		t.Fatal(err)
	}
	var notes []map[string]float64
	for _, part := range parsed["voice_parts"].([]any) {
		for _, note := range part.(map[string]any)["notes"].([]any) {
			values := map[string]float64{}
			list, _ := note.(map[string]any)["phoneme_expressions"].([]any)
			for _, item := range list {
				obj := item.(map[string]any)
				switch v := obj["value"].(type) {
				case int:
					values[obj["abbr"].(string)] = float64(v)
				case float64:
					values[obj["abbr"].(string)] = v
				}
			}
			notes = append(notes, values)
		}
	}
	return parsed["expressions"].(map[string]any), notes, parsed["tracks"].([]any)
}

func flagTestUtterance(voicebank, resampler, utteranceFlags string, overrides ...UtauTTSPhonemeOverride) UtauTTSUtterance {
	return UtauTTSUtterance{
		Text: "あい", VoicebankID: voicebank, Tone: "C4",
		Renderer: "classic", Resampler: resampler, Wavtool: "convergence",
		FlagEntries:      flagEntries(utteranceFlags),
		PhonemeOverrides: overrides,
		MoraDurationMS:   120, PauseDurationMS: 180,
		AnalysisCache: UtauTTSAnalysisCache{
			Morae: []UtauTTSMora{
				{Position: 0, Mora: "あ", Vowel: "a"},
				{Position: 1, Mora: "い", Vowel: "i"},
			},
		},
	}
}

func TestExportUSTXIncludesLayeredFlagExpressions(t *testing.T) {
	project := &UtauTTSProject{
		Format: utauTTSProjectFormat, FormatVersion: 10,
		Utterances: []UtauTTSUtterance{flagTestUtterance("足立レイ", "moresampler/moresampler.exe", "g-5B60Mt+20",
			UtauTTSPhonemeOverride{Position: intPtr(1), Role: "mora", FlagEntries: flagEntries("B80H15")},
			UtauTTSPhonemeOverride{Position: intPtr(1), Role: "transition", FlagEntries: flagEntries("g+50")},
		)},
	}
	data, err := ExportUSTX(project, ExportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	exprs, notes, tracks := noteExpressions(t, data)
	mtExpr, ok := exprs["mt"].(map[string]any)
	if !ok || mtExpr["flag"] != "Mt" || mtExpr["skip_output_if_default"] != true {
		t.Fatalf("expected custom mt flag expression in USTX, got %v", exprs["mt"])
	}
	rs := tracks[0].(map[string]any)["renderer_settings"].(map[string]any)
	if rs["renderer"] != "CLASSIC" || rs["resampler"] != filepath.FromSlash("moresampler/moresampler.exe") {
		t.Fatalf("unexpected renderer_settings: %+v", rs)
	}
	if notes[0]["gen"] != -5 || notes[0]["bre"] != 60 || notes[0]["mt"] != 20 {
		t.Fatalf("note 0 phoneme_expressions = %+v", notes[0])
	}
	if notes[1]["gen"] != -5 || notes[1]["bre"] != 80 || notes[1]["mt"] != 20 || notes[1]["lpf"] != 15 {
		t.Fatalf("note 1 phoneme_expressions = %+v", notes[1])
	}
}

func TestExportUSTXWritesToggleFlagsAsOptions(t *testing.T) {
	project := &UtauTTSProject{
		Format: utauTTSProjectFormat, FormatVersion: 10,
		Utterances: []UtauTTSUtterance{flagTestUtterance("足立レイ", "moresampler.exe", "",
			UtauTTSPhonemeOverride{Position: intPtr(1), Role: "mora", FlagEntries: flagEntries("eg10g20")},
		)},
	}
	data, err := ExportUSTX(project, ExportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	exprs, notes, _ := noteExpressions(t, data)
	toggle, ok := exprs["e"].(map[string]any)
	if !ok || toggle["type"] != "Options" || toggle["is_flag"] != true {
		t.Fatalf("toggle expression = %v", exprs["e"])
	}
	options, _ := toggle["options"].([]any)
	if len(options) != 2 || options[0] != "" || options[1] != "e" {
		t.Fatalf("toggle options = %v", options)
	}
	if len(notes[0]) != 0 {
		t.Fatalf("note 0 should have no flags, got %+v", notes[0])
	}
	if notes[1]["e"] != 1 || notes[1]["gen"] != 20 {
		t.Fatalf("note 1 phoneme_expressions = %+v", notes[1])
	}
}

func TestExportUSTXSeparatesTracksByTools(t *testing.T) {
	project := &UtauTTSProject{
		Format: utauTTSProjectFormat, FormatVersion: 10,
		Utterances: []UtauTTSUtterance{
			flagTestUtterance("足立レイ", "moresampler.exe", ""),
			flagTestUtterance("足立レイ", "fresamp.exe", ""),
			flagTestUtterance("足立レイ", "moresampler.exe", ""),
		},
	}
	data, err := ExportUSTX(project, ExportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var parsed USTXProject
	if err := yaml.Unmarshal(data, &parsed); err != nil {
		t.Fatal(err)
	}
	if len(parsed.Tracks) != 2 || parsed.VoiceParts[0].TrackNo != 0 || parsed.VoiceParts[1].TrackNo != 1 || parsed.VoiceParts[2].TrackNo != 0 {
		t.Fatalf("tracks = %+v, parts = %d/%d/%d", parsed.Tracks, parsed.VoiceParts[0].TrackNo, parsed.VoiceParts[1].TrackNo, parsed.VoiceParts[2].TrackNo)
	}
}

func TestExportUSTXUsesDescriptorsToSplitFlags(t *testing.T) {
	descriptors := []flags.Descriptor{
		flags.Numerical("M1", "Custom 1", "m1", "custom", 0, 10, 0, "manifest"),
		flags.Numerical("M2", "Custom 2", "m2", "custom", 0, 10, 0, "manifest"),
	}
	project := &UtauTTSProject{
		Format: utauTTSProjectFormat, FormatVersion: 10,
		Utterances: []UtauTTSUtterance{flagTestUtterance("足立レイ", "custom.exe", "M15M27")},
	}
	data, err := ExportUSTX(project, ExportOptions{FlagDescriptors: func(renderer, resampler string) []flags.Descriptor {
		if renderer != "classic" || resampler != "custom.exe" {
			t.Fatalf("FlagDescriptors(%q, %q)", renderer, resampler)
		}
		return descriptors
	}})
	if err != nil {
		t.Fatal(err)
	}
	exprs, notes, _ := noteExpressions(t, data)
	if notes[0]["m1"] != 5 || notes[0]["m2"] != 7 {
		t.Fatalf("note 0 phoneme_expressions = %+v", notes[0])
	}
	if m1 := exprs["m1"].(map[string]any); m1["name"] != "Custom 1" || m1["max"] != 10 {
		t.Fatalf("m1 expression = %+v", m1)
	}
}

func TestExportUSTXWritesOptionsDescriptorsAsOneExpression(t *testing.T) {
	descriptors := []flags.Descriptor{
		{Flag: "e", Name: "Stretch", Abbr: "str", Type: "options", Options: []string{"", "e", "E"}, Source: "manifest"},
	}
	project := &UtauTTSProject{
		Format: utauTTSProjectFormat, FormatVersion: 10,
		Utterances: []UtauTTSUtterance{flagTestUtterance("足立レイ", "custom.exe", "E")},
	}
	data, err := ExportUSTX(project, ExportOptions{FlagDescriptors: func(string, string) []flags.Descriptor {
		return descriptors
	}})
	if err != nil {
		t.Fatal(err)
	}
	exprs, notes, _ := noteExpressions(t, data)
	if notes[0]["str"] != 2 {
		t.Fatalf("note 0 phoneme_expressions = %+v", notes[0])
	}
	expr := exprs["str"].(map[string]any)
	options, _ := expr["options"].([]any)
	if expr["type"] != "Options" || len(options) != 3 || options[2] != "E" {
		t.Fatalf("str expression = %+v", expr)
	}
}

func TestExportUSTXOptionsExpressionsEmitOptionsArray(t *testing.T) {
	project := &UtauTTSProject{
		Format:        utauTTSProjectFormat,
		FormatVersion: 5,
		Utterances: []UtauTTSUtterance{{
			Text: "あ", VoicebankID: "vb", Tone: "C4",
			MoraDurationMS: 140, PauseDurationMS: 180,
			AnalysisCache: UtauTTSAnalysisCache{
				Reading: "ア",
				Morae:   []UtauTTSMora{{Position: 0, Mora: "あ", Vowel: "a"}},
			},
		}},
	}
	data, err := ExportUSTX(project, ExportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := yaml.Unmarshal(data, &parsed); err != nil {
		t.Fatal(err)
	}
	expressions, ok := parsed["expressions"].(map[string]any)
	if !ok {
		t.Fatalf("expressions missing or unexpected type: %T", parsed["expressions"])
	}
	for abbr, rawExpr := range expressions {
		expr, ok := rawExpr.(map[string]any)
		if !ok {
			t.Fatalf("expression %q unexpected type: %T", abbr, rawExpr)
		}
		options, hasOptions := expr["options"]
		if expr["type"] == "Options" {
			if !hasOptions {
				t.Fatalf("Options expression %q missing options key in YAML", abbr)
			}
			if _, ok := options.([]any); !ok {
				t.Fatalf("Options expression %q options = %#v (%T), want slice", abbr, options, options)
			}
		} else if hasOptions {
			t.Fatalf("non-Options expression %q unexpectedly has options key: %#v", abbr, options)
		}
	}
}
