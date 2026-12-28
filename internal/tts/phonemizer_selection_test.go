package tts

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/oto"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

func bankWithAliases(aliases ...string) *voicebank.Bank {
	bank := &voicebank.Bank{Entries: map[string][]oto.Entry{}}
	for _, alias := range aliases {
		bank.Entries[alias] = []oto.Entry{{Alias: alias}}
	}
	return bank
}

func TestResolvePronunciationChoosesPhonemizer(t *testing.T) {
	aliases := []string{"- h@", "h{", "@ l"}
	delta := bankWithAliases(aliases...)
	root := t.TempDir()
	var otoData strings.Builder
	for _, alias := range aliases {
		otoData.WriteString("a.wav=" + alias + ",0,0,0,0,0\n")
	}
	if err := os.WriteFile(filepath.Join(root, "oto.ini"), []byte(otoData.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	kana := bankWithAliases("あ", "か")
	const reading = "HH AH0 L OW1"
	for _, test := range []struct {
		name string
		cfg  Config
		want string
	}{
		{"suggested by the voicebank", Config{Language: "en", Reading: reading, Voicebank: delta}, linguistics.PhonemizerEnglishDelta},
		{"suggested by the voicebank path", Config{Language: "en", Reading: reading, VoicebankPath: root}, linguistics.PhonemizerEnglishDelta},
		{"explicit phonemizer", Config{Language: "en", Reading: reading, Voicebank: delta, Phonemizer: linguistics.PhonemizerEnglishVCCV}, linguistics.PhonemizerEnglishVCCV},
		{"automatic", Config{Language: "en", Reading: reading, Voicebank: delta, Phonemizer: "auto"}, linguistics.PhonemizerEnglishDelta},
		{"English on a Japanese voicebank", Config{Language: "en", Reading: reading, Voicebank: kana}, linguistics.PhonemizerEnglishApproximate},
		{"Chinese on a Japanese voicebank", Config{Language: "zh", Reading: "ni3 hao3", Voicebank: kana}, linguistics.PhonemizerChineseApproximate},
		{"Spanish on an English voicebank", Config{Language: "es", Text: "hola", Voicebank: delta}, linguistics.PhonemizerSpanishApproximate},
		{"Japanese on an English voicebank", Config{Language: "ja", Reading: "アカ", Voicebank: delta}, linguistics.PhonemizerJapaneseApproximate},
		{"Japanese on an English voicebank with kana", Config{Language: "ja", Reading: "アカ", Voicebank: bankWithAliases("- h@", "h{", "@ l", "- あ", "い", "う", "え", "お", "か")}, linguistics.PhonemizerJapanese},
	} {
		language, phonemizer, _, _, err := ResolvePronunciation(test.cfg)
		if err != nil {
			t.Fatalf("%s: %v", test.name, err)
		}
		if language != test.cfg.Language || phonemizer != test.want {
			t.Errorf("%s: got %s/%s, want %s/%s", test.name, language, phonemizer, test.cfg.Language, test.want)
		}
	}
}
