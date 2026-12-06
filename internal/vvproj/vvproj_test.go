package vvproj

import (
	"encoding/json"
	"testing"
)

const talkSample = `{
  "appVersion": "0.25.2",
  "talk": {
    "audioKeys": ["b", "a"],
    "audioItems": {
      "a": {
        "text": "こんにちは",
        "voice": {"engineId": "", "speakerId": "", "styleId": 3},
        "query": {"speedScale": 1.5, "pitchScale": 0.1, "intonationScale": 0.8, "volumeScale": 1.2,
          "accentPhrases": [{"moras": [{"text": "コ", "consonant": "k", "vowel": "o", "pitch": 5.4},
                                       {"text": "ン", "vowel": "N", "pitch": 4.9}],
                             "accent": 1, "isInterrogative": false,
                             "pauseMora": {"text": "、", "vowel": "pau", "pitch": 0}}],
          "kana": "コ'ンニチハ"}
      },
      "b": {"text": "おはよう", "styleId": 7, "query": {}},
      "c": {"text": "   ", "query": {}}
    }
  }
}`

func TestParseUsesAudioKeysOrder(t *testing.T) {
	document, err := Parse([]byte(talkSample))
	if err != nil {
		t.Fatal(err)
	}
	if len(document.Items) != 2 {
		t.Fatalf("items = %d, want 2", len(document.Items))
	}
	if document.Items[0].Text != "おはよう" || document.Items[1].Text != "こんにちは" {
		t.Fatalf("audioKeysの順になっていません: %+v", document.Items)
	}
	if document.Skipped != 1 {
		t.Fatalf("skipped = %d, want 1", document.Skipped)
	}
	item := document.Items[1]
	if item.StyleID != 3 {
		t.Fatalf("style = %d, want 3", item.StyleID)
	}
	if item.SpeedScale != 1.5 || item.IntonationScale != 0.8 || item.VolumeScale != 1.2 || item.PitchScale != 0.1 {
		t.Fatalf("scales = %+v", item)
	}
	if len(item.AccentPhrases) != 1 || len(item.AccentPhrases[0].Moras) != 2 {
		t.Fatalf("accent phrases = %+v", item.AccentPhrases)
	}
	if item.AccentPhrases[0].Pause == nil || item.AccentPhrases[0].Pause.Text != "、" {
		t.Fatalf("pause mora = %+v", item.AccentPhrases[0].Pause)
	}
}

func TestParseAcceptsLegacyTopLevelLayout(t *testing.T) {
	legacy := `{"audioKeys": ["x"], "audioItems": {"x": {"text": "テスト", "styleId": 2}}}`
	document, err := Parse([]byte(legacy))
	if err != nil {
		t.Fatal(err)
	}
	if len(document.Items) != 1 || document.Items[0].StyleID != 2 {
		t.Fatalf("items = %+v", document.Items)
	}
	// queryが無くても倍率はVOICEVOXの既定値で埋める
	if document.Items[0].SpeedScale != 1 || document.Items[0].IntonationScale != 1 {
		t.Fatalf("defaults = %+v", document.Items[0])
	}
}

func TestParseRejectsProjectWithoutTalk(t *testing.T) {
	if _, err := Parse([]byte(`{"appVersion": "0.25.2", "song": {}}`)); err == nil {
		t.Fatal("トークの無いファイルを受け付けました")
	}
}

func TestBuildWritesTalkAndKeepsSong(t *testing.T) {
	data, err := Build([]Item{{
		Text:            "テスト",
		StyleID:         3,
		SpeedScale:      1.2,
		IntonationScale: 0.9,
		AccentPhrases: []AccentPhrase{{
			Moras:  []Mora{{Text: "テ", Consonant: "t", Vowel: "e", Pitch: 5.1}},
			Accent: 1,
		}},
		Kana: "テ'スト",
	}}, "")
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		AppVersion string `json:"appVersion"`
		Talk       struct {
			AudioKeys  []string       `json:"audioKeys"`
			AudioItems map[string]any `json:"audioItems"`
		} `json:"talk"`
		Song map[string]any `json:"song"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	if document.AppVersion != DefaultAppVersion {
		t.Fatalf("appVersion = %q", document.AppVersion)
	}
	if len(document.Talk.AudioKeys) != 1 || len(document.Talk.AudioItems) != 1 {
		t.Fatalf("talk = %+v", document.Talk)
	}
	if document.Song["tpqn"] != float64(480) {
		t.Fatalf("song = %+v", document.Song)
	}
	// 書き出したものを読み直しても同じ内容になる
	parsed, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Items) != 1 || parsed.Items[0].Text != "テスト" || parsed.Items[0].StyleID != 3 {
		t.Fatalf("round trip = %+v", parsed.Items)
	}
	if len(parsed.Items[0].AccentPhrases) != 1 || parsed.Items[0].AccentPhrases[0].Moras[0].Consonant != "t" {
		t.Fatalf("round trip phrases = %+v", parsed.Items[0].AccentPhrases)
	}
}

func TestBuildRejectsEmptyItems(t *testing.T) {
	if _, err := Build(nil, ""); err == nil {
		t.Fatal("空のトークを書き出しました")
	}
}
