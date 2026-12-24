package tts

import (
	"testing"

	"github.com/yh2237/UtauTTS/internal/prosody"
)

func TestProsodyComputationKeyDistinguishesInMemoryModels(t *testing.T) {
	first := &prosody.Model{ID: "first"}
	second := &prosody.Model{ID: "second"}
	cfgA := Config{Text: "テスト", Language: "ja", ProsodyModel: first}
	cfgB := Config{Text: "テスト", Language: "ja", ProsodyModel: second}
	if prosodyComputationKeyFor(cfgA) == prosodyComputationKeyFor(cfgB) {
		t.Fatal("distinct in-memory ProsodyModel pointers produced the same cache key")
	}
}
