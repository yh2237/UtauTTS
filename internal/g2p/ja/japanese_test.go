package ja

import (
	"context"
	"testing"

	"github.com/yh2237/UtauTTS/internal/g2p"
)

func TestApplyDictionary(t *testing.T) {
	t.Run("prefers longest surface", testApplyDictionaryPrefersLongestSurface)
	t.Run("analysis uses katakana reading", testApplyDictionaryForAnalysisUsesKatakanaReading)
}

func testApplyDictionaryPrefersLongestSurface(t *testing.T) {
	got := ApplyDictionary("東京都", map[string]string{
		"東京":  "とうきょう",
		"東京都": "とうきょうと",
	})
	if got != "とうきょうと" {
		t.Fatalf("replacement = %q", got)
	}
}

func testApplyDictionaryForAnalysisUsesKatakanaReading(t *testing.T) {
	got := ApplyDictionaryForAnalysis("v8を使う。", map[string]string{"v8": "ぶいはち"})
	if got != "ブイハチを使う。" {
		t.Fatalf("replacement = %q", got)
	}
}

func TestAnalyzeReadsDictionaryAppliedText(t *testing.T) {
	var read string
	utterance, err := analyzer{}.Analyze(context.Background(), g2p.Input{
		Text:       "v8を使う。",
		Dictionary: map[string]string{"v8": "ぶいはち"},
		Reader: func(_ context.Context, text string) (string, error) {
			read = text
			return "ブイハチヲツカウ。", nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if read != "ブイハチを使う。" || utterance.Reading != "ブイハチヲツカウ。" || len(utterance.Morae) != 9 {
		t.Fatalf("read %q, reading %q, %d morae", read, utterance.Reading, len(utterance.Morae))
	}
}

func TestAnalyzeKeepsExplicitReading(t *testing.T) {
	utterance, err := analyzer{}.Analyze(context.Background(), g2p.Input{Text: "今日", Reading: "きょう"})
	if err != nil {
		t.Fatal(err)
	}
	if utterance.Reading != "きょう" {
		t.Fatalf("reading = %q", utterance.Reading)
	}
	if _, err := (analyzer{}).Analyze(context.Background(), g2p.Input{Text: "今日"}); err == nil {
		t.Fatal("text without a reader was accepted")
	}
}

func TestAnalyzeIgnoresTextWithoutLetters(t *testing.T) {
	utterance, err := analyzer{}.Analyze(context.Background(), g2p.Input{Text: "🙂♪"})
	if err != nil || utterance.Reading != "" || len(utterance.Morae) != 0 {
		t.Fatalf("utterance = %#v, err = %v", utterance, err)
	}
}

func TestReadingCorrectionsRespectContextAndDictionary(t *testing.T) {
	text := "緑黄色野菜、黄色の花、糸が解る、よく解る、延々と"
	got := ApplyDictionaryForAnalysis(text, map[string]string{"延々": "のびのび"})
	if got != "緑黄色野菜、キイロの花、糸が解る、よくワカル、ノビノビと" {
		t.Fatal(got)
	}
}

func TestReadingCorrectionsUseNanForPronounBeforeParticles(t *testing.T) {
	text := "何の話、何でも、何とか、何なのか、幾何の試験、何ですか、何せ。"
	want := "ナンノ話、ナンデモ、ナントカ、ナンナのか、幾何の試験、ナンデスカ、ナンセ。"
	if got := ApplyDictionaryForAnalysis(text, nil); got != want {
		t.Fatalf("replacement = %q, want %q", got, want)
	}
	if got := ApplyDictionaryForAnalysis("何の", map[string]string{"何の": "なにの"}); got != "ナニノ" {
		t.Fatalf("dictionary reading = %q, want %q", got, "ナニノ")
	}
}
