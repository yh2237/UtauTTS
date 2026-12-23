package tts

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/yh2237/UtauTTS/internal/acousticmodel"
)

func TestVoiceAdaptationFile(t *testing.T) {
	file := voiceAdaptationFile{path: filepath.Join(t.TempDir(), "voice-adaptation", "bank.json"), source: "a"}
	want := &acousticmodel.Adaptation{}
	want.Voiced.Weight[1][2], want.Unvoiced.Bias[3] = 0.1, -2
	file.save(want)
	if got := file.load(); !reflect.DeepEqual(got, want) {
		t.Fatalf("adaptation = %+v", got)
	}
	file.source = "b"
	if got := file.load(); got != nil {
		t.Fatalf("adaptation of a changed voicebank = %+v", got)
	}
}
