package wavfile

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/yh2237/audiodsp/wav"
)

func TestWriteRejectsEmptyPCMWithoutReplacingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "output.wav")
	if err := os.WriteFile(path, []byte("existing"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Write(path, &wav.PCM{SampleRate: 16000, Channels: 1}); err == nil {
		t.Fatal("empty PCM accepted")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "existing" {
		t.Fatalf("failed write replaced the file: %q, %v", data, err)
	}
}

func TestBytesRejectsMisalignedPCM(t *testing.T) {
	if data := Bytes(&wav.PCM{SampleRate: 16000, Channels: 2, Data: make([]int16, 3)}); data != nil {
		t.Fatalf("encoded %d bytes of misaligned PCM", len(data))
	}
}
