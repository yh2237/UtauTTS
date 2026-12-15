package synth

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/yh2237/UtauTTS/internal/plugin"
)

func TestServiceUsesUniG2PModelPath(t *testing.T) {
	model := os.Getenv("UTAUTTS_UNIG2P_MODEL")
	if model == "" {
		t.Skip("set UTAUTTS_UNIG2P_MODEL to exercise UniG2P integration")
	}
	for _, name := range []string{"model.json", "model.safetensors"} {
		if _, err := os.Stat(filepath.Join(model, name)); err != nil {
			t.Skipf("UniG2P model not available: %v", err)
		}
	}
	service := NewService(&plugin.Catalog{}, "", "", model, nil)
	tests := []struct {
		name, language, text, wantReading string
	}{
		{"ja", "ja", "今日はいい天気ですね。", "きょーわいいてんきですね."},
		{"en", "en", "This is a test message in English.", "DH IH1 S | IH1 Z | AH0 | T EH1 S T | M EH1 S AH0 JH | IH0 N | IH1 NG G L IH0 SH | SP"},
		{"zh", "zh", "这是一条中文测试信息。", "zhe4 shi4 yi1 tiao2 zhong1 wen2 ce4 shi4 xin4 xi1 |"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			preview, err := service.AnalyzeContext(context.Background(), Request{
				Text: tc.text, Language: tc.language,
			})
			if err != nil {
				t.Fatal(err)
			}
			if preview.Reading != tc.wantReading {
				t.Fatalf("reading = %q, want %q", preview.Reading, tc.wantReading)
			}
		})
	}
}
