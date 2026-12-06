package native

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yh2237/UtauTTS/internal/vvproj"
)

const importSample = `{
  "appVersion": "0.25.2",
  "talk": {
    "audioKeys": ["one", "two", "three"],
    "audioItems": {
      "one": {"text": "おはよう", "voice": {"styleId": 3}, "query": {"speedScale": 2}},
      "two": {"text": "こんばんは", "voice": {"styleId": 3}, "query": {"speedScale": 0.5, "intonationScale": 1.4}},
      "three": {"text": "", "query": {}}
    }
  }
}`

func TestImportVvprojBuildsUtterances(t *testing.T) {
	engine := newTestEngine(t, Config{VoiceDir: t.TempDir()})
	path := filepath.Join(t.TempDir(), "talk.vvproj")
	if err := os.WriteFile(path, []byte(importSample), 0o644); err != nil {
		t.Fatal(err)
	}
	request, err := json.Marshal(map[string]any{
		"path": path, "voicebank_id": "bank", "language": "ja",
		"base_mora_ms": 150, "base_pause_ms": 300,
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := engine.Call("importVvproj", request)
	if err != nil {
		t.Fatal(err)
	}
	var response struct {
		Project struct {
			Format     string `json:"format"`
			Utterances []struct {
				Text            string  `json:"text"`
				VoicebankID     string  `json:"voicebank_id"`
				Language        string  `json:"language"`
				MoraDurationMS  float64 `json:"mora_duration_ms"`
				PauseDurationMS float64 `json:"pause_duration_ms"`
				Intonation      float64 `json:"intonation"`
				ApplyPitch      bool    `json:"apply_pitch"`
			} `json:"utterances"`
		} `json:"project"`
		Imported int `json:"imported"`
		Skipped  int `json:"skipped"`
	}
	if err := json.Unmarshal(result, &response); err != nil {
		t.Fatal(err)
	}
	if response.Project.Format != "utautts-project" {
		t.Fatalf("format = %q", response.Project.Format)
	}
	if response.Imported != 2 || response.Skipped != 1 {
		t.Fatalf("imported = %d, skipped = %d", response.Imported, response.Skipped)
	}
	items := response.Project.Utterances
	if items[0].Text != "おはよう" || items[1].Text != "こんばんは" {
		t.Fatalf("順序か本文が違います: %+v", items)
	}
	if items[0].VoicebankID != "bank" || items[0].Language != "ja" || !items[0].ApplyPitch {
		t.Fatalf("音源か言語が入っていません: %+v", items[0])
	}
	// speedScale 2 でモーラ長は半分、0.5 で2倍になる
	if items[0].MoraDurationMS != 75 || items[1].MoraDurationMS != 300 {
		t.Fatalf("mora durations = %v, %v", items[0].MoraDurationMS, items[1].MoraDurationMS)
	}
	if items[1].PauseDurationMS != 600 {
		t.Fatalf("pause duration = %v", items[1].PauseDurationMS)
	}
	if items[1].Intonation != 1.4 {
		t.Fatalf("intonation = %v", items[1].Intonation)
	}
}

func TestImportVvprojRejectsSongOnlyFile(t *testing.T) {
	engine := newTestEngine(t, Config{VoiceDir: t.TempDir()})
	path := filepath.Join(t.TempDir(), "song.vvproj")
	if err := os.WriteFile(path, []byte(`{"appVersion":"0.25.2","song":{"tpqn":480}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	request, _ := json.Marshal(map[string]any{"path": path})
	if _, err := engine.Call("importVvproj", request); err == nil {
		t.Fatal("歌唱だけのプロジェクトを受け付けました")
	} else if !strings.Contains(err.Error(), "audioItems") {
		t.Fatalf("エラー内容が不親切です: %v", err)
	}
}

func TestExportVvprojWritesTalkItems(t *testing.T) {
	engine := newTestEngine(t, Config{VoiceDir: t.TempDir()})
	outputPath := filepath.Join(t.TempDir(), "out.vvproj")
	project := map[string]any{
		"format": "utautts-project", "format_version": 10,
		"utterances": []any{
			map[string]any{
				"text": "おはよう", "voicebank_id": "bank", "language": "ja",
				"mora_duration_ms": 100, "intonation": 1.2, "apply_pitch": true,
				"pitch_points": []float64{0, 120},
				"analysis_cache": map[string]any{"reading": "オハヨー", "morae": []any{
					map[string]any{"mora": "お", "vowel": "o"},
					map[string]any{"mora": "は", "consonant": "h", "vowel": "a"},
					map[string]any{"mora": "よ", "consonant": "y", "vowel": "o"},
					map[string]any{"mora": "ー", "vowel": "o"},
					map[string]any{"mora": "", "pause": true},
					map[string]any{"mora": "ね", "consonant": "n", "vowel": "e"},
				}},
			},
			map[string]any{"text": "   ", "voicebank_id": "bank"},
		},
	}
	request, err := json.Marshal(map[string]any{
		"output_path": outputPath, "project": project, "base_mora_ms": 150,
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := engine.Call("exportVvproj", request)
	if err != nil {
		t.Fatal(err)
	}
	var response struct {
		Path     string `json:"vvproj_path"`
		Exported int    `json:"exported"`
		Skipped  int    `json:"skipped"`
	}
	if err := json.Unmarshal(result, &response); err != nil {
		t.Fatal(err)
	}
	if response.Exported != 1 || response.Skipped != 1 {
		t.Fatalf("exported = %d, skipped = %d", response.Exported, response.Skipped)
	}
	data, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	document, err := vvproj.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	item := document.Items[0]
	if item.Text != "おはよう" {
		t.Fatalf("text = %q", item.Text)
	}
	// 150ms / 100ms = 1.5倍速
	if item.SpeedScale != 1.5 {
		t.Fatalf("speed = %v", item.SpeedScale)
	}
	if item.IntonationScale != 1.2 {
		t.Fatalf("intonation = %v", item.IntonationScale)
	}
	if len(item.AccentPhrases) != 2 {
		t.Fatalf("無音でアクセント句が分かれていません: %+v", item.AccentPhrases)
	}
	if item.AccentPhrases[0].Pause == nil {
		t.Fatalf("句の末尾に無音が入っていません: %+v", item.AccentPhrases[0])
	}
	if got := item.AccentPhrases[0].Moras[1].Consonant; got != "h" {
		t.Fatalf("子音が入っていません: %q", got)
	}
	if item.AccentPhrases[0].Moras[1].Pitch <= item.AccentPhrases[0].Moras[0].Pitch {
		t.Fatalf("ピッチの山がアクセントに反映されていません: %+v", item.AccentPhrases[0].Moras)
	}
	if !strings.HasPrefix(item.Kana, "おは") {
		t.Fatalf("kana = %q", item.Kana)
	}
}
