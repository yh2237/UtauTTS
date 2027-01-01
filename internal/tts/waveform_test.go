package tts

import (
	"testing"

	"github.com/yh2237/UtauTTS/internal/linguistics"
)

func TestPredictProsodyWaveform(t *testing.T) {
	for _, cfg := range []Config{
		{Language: linguistics.LanguageEnglish, Phonemizer: linguistics.PhonemizerEnglishDelta, Reading: "HH AH0 L OW1"},
		{Language: linguistics.LanguageSpanish, Reading: "ˈo.la"},
		{Language: linguistics.LanguagePortuguese, Reading: "ˈɔ.læ"},
		{Language: linguistics.LanguageKorean, Reading: "안녕"},
	} {
		preview, err := PredictProsody(cfg)
		if err != nil {
			t.Fatalf("PredictProsody %s waveform = %v", cfg.Language, err)
		}
		if len(preview.Morae) != 2 {
			t.Fatalf("%s morae = %d, want 2", cfg.Language, len(preview.Morae))
		}
	}
}
