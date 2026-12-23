package openutau

import (
	"encoding/json"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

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
	if _, err := ParseUtauTTSProject([]byte(`{"format":"utautts-project","format_version":1,"utterances":[{"tone":"C4","analysis_cache":{}}]}`)); err == nil {
		t.Error("expected error for missing voicebank_id")
	}
	if _, err := ParseUtauTTSProject([]byte(`{"format":"utautts-project","format_version":1,"utterances":[{"voicebank_id":"bank","tone":"H9","analysis_cache":{}}]}`)); err == nil {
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
		"track_name: Track 1", "track_name: Track 2",
		"name: みなさん、こんにちは",
		"voice_parts:",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("export missing %q\n%s", want, text)
		}
	}

	var parsed map[string]any
	if err := yaml.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("exported YAML does not parse: %v", err)
	}
	for key, raw := range parsed["expressions"].(map[string]any) {
		expr := raw.(map[string]any)
		if expr["type"] == "Options" {
			if _, ok := expr["options"].([]any); !ok {
				t.Errorf("%s options must be an array", key)
			}
		}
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
	if secondPart["position"].(int) < last["position"].(int)+last["duration"].(int)+ustxResolution {
		t.Fatal("utterances must be at least one beat apart")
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

func TestExportUSTXPortableNotes(t *testing.T) {
	u, r := renditionUtterance()
	u.VoicebankID = "group/足立レイ"
	if err := json.Unmarshal([]byte(`{"color":"Soft","renderer":"classic","resampler":"custom.exe","wavtool":"custom-tool","flag_entries":[{"name":"g"}],"phoneme_overrides":[{"position":0,"role":"mora"}]}`), &u); err != nil {
		t.Fatal(err)
	}
	volume := 75.0
	r.Morae[0].Volume = &volume
	data, err := ExportUSTX(&UtauTTSProject{Utterances: []UtauTTSUtterance{u}}, ExportOptions{Renditions: []*Rendition{r}})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"足立レイ", "Soft", "custom.exe", "custom-tool", "singer:", "phonemizer:", "renderer_settings:", "voice_color_names:", "phoneme_overrides:"} {
		if strings.Contains(string(data), key) {
			t.Errorf("unexpected %q in USTX", key)
		}
	}
	for i, note := range parseExportedNotes(t, data) {
		expr := note.PhonemeExpressions
		if i == 0 {
			if len(expr) != 1 || expr[0].Abbr != "vol" || expr[0].Value != volume {
				t.Fatalf("volume = %+v", expr)
			}
		} else if len(expr) > 0 {
			t.Fatalf("unexpected expressions: %+v", expr)
		}
	}
}
