package reference

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/tts"
)

// TestReferenceProvidersは、モデルの有無で一覧が変わることを確かめる。
func TestReferenceProviders(t *testing.T) {
	if providers := ReferenceProviders(""); providers != nil {
		t.Fatalf("providers for an empty folder: %v", providers)
	}
	if providers := ReferenceProviders(t.TempDir()); providers != nil {
		t.Fatalf("providers for a folder without models: %v", providers)
	}
}

func TestWebReferenceVoices(t *testing.T) {
	dir := t.TempDir()
	manifest := []byte(`{"models":["kokoro-v1_0"],"voices":["ef_dora"]}`)
	if err := os.WriteFile(filepath.Join(dir, "inference.json"), manifest, 0600); err != nil {
		t.Fatal(err)
	}
	providers := ReferenceProviders(dir)
	if len(providers) != 2 || providers[0].Language != "en" || providers[1].Language != "es" {
		t.Fatalf("providers: %+v", providers)
	}
	voices := ReferenceModels(dir).SharedVoices
	if len(voices) != 1 || voices[providers[1].ID] != filepath.Join(dir, "ef_dora.pt") {
		t.Fatalf("shared voices: %v", voices)
	}
}

func TestJapaneseReferenceMatchingIsUnavailable(t *testing.T) {
	if _, err := tts.PredictProsody(tts.Config{
		Method:   tts.MethodReferenceMatching,
		Language: linguistics.LanguageJapanese,
		Reading:  "コンニチハ",
	}); err == nil || !strings.Contains(err.Error(), `reference synthesis is not available for "ja"`) {
		t.Fatalf("PredictProsody ja reference error = %v", err)
	}
}
