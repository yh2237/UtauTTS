package all_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/yh2237/UtauTTS/internal/g2p"
	_ "github.com/yh2237/UtauTTS/internal/g2p/all"
	"github.com/yh2237/UtauTTS/internal/linguistics"
)

func modelDirectory(t *testing.T) string {
	t.Helper()
	dir := os.Getenv("UTAUTTS_UNIG2P_MODEL")
	if dir == "" {
		t.Skip("set UTAUTTS_UNIG2P_MODEL to exercise UniG2P integration")
	}
	for _, name := range []string{"model.json", "model.safetensors"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Skipf("UniG2P model not available: %v", err)
		}
	}
	return dir
}

func TestUniG2PJapanese(t *testing.T) {
	model := modelDirectory(t)
	utterance, err := g2p.Analyze(context.Background(), "ja", g2p.Input{
		Text:            "今日は図書館に行く。",
		Dictionary:      map[string]string{"図書館": "ほんのいえ"},
		UniG2PModelPath: model,
	})
	if err != nil {
		t.Fatal(err)
	}
	if utterance.Reading != "きょーわほんのいえにいく." {
		t.Fatalf("reading = %q", utterance.Reading)
	}
	if len(utterance.Morae) == 0 {
		t.Fatal("no morae")
	}
}

func TestUniG2PEnglish(t *testing.T) {
	model := modelDirectory(t)
	utterance, err := g2p.Analyze(context.Background(), "en", g2p.Input{
		Text:            "PyTorch and Zundamon.",
		Dictionary:      map[string]string{"Zundamon": "Z AH0 N D AE1 M AH0 N"},
		UniG2PModelPath: model,
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "P AY1 T AO2 R CH | AH0 N D | Z AH0 N D AE1 M AH0 N | SP"
	if utterance.Reading != want {
		t.Fatalf("reading = %q, want %q", utterance.Reading, want)
	}
	if len(utterance.Morae) == 0 {
		t.Fatal("no morae")
	}
}

func TestUniG2PChinese(t *testing.T) {
	model := modelDirectory(t)
	utterance, err := g2p.Analyze(context.Background(), "zh", g2p.Input{
		Text:            "银行在重庆。",
		Dictionary:      map[string]string{"银行": "yin2 hang2"},
		UniG2PModelPath: model,
	})
	if err != nil {
		t.Fatal(err)
	}
	if utterance.Reading != "yin2 hang2 zai4 chong2 qing4 |" {
		t.Fatalf("reading = %q", utterance.Reading)
	}
	if len(utterance.Morae) != 6 || !utterance.Morae[5].Pause {
		t.Fatalf("morae = %#v", utterance.Morae)
	}
}

func TestUniG2PMissingModelFallsBack(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	english, err := g2p.Analyze(context.Background(), "en", g2p.Input{
		Text:            "hello",
		UniG2PModelPath: missing,
	})
	if err != nil {
		t.Fatal(err)
	}
	if english.Phonemizer != linguistics.PhonemizerEnglish || len(english.Morae) == 0 {
		t.Fatalf("english = %#v", english)
	}
	chinese, err := g2p.Analyze(context.Background(), "zh", g2p.Input{
		Text:            "你好",
		UniG2PModelPath: missing,
	})
	if err != nil {
		t.Fatal(err)
	}
	if chinese.Reading != "ni3 hao3" || len(chinese.Morae) != 2 {
		t.Fatalf("chinese = %#v", chinese)
	}
}
