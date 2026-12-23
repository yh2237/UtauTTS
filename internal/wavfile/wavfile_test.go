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

func TestReadHeaderReadsMetadataAndRejectsCorruptFiles(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.wav")
	if err := Write(good, &wav.PCM{SampleRate: 48000, Channels: 2, Data: make([]int16, 4800)}); err != nil {
		t.Fatal(err)
	}
	header, err := ReadHeader(good)
	if err != nil {
		t.Fatal(err)
	}
	if header.SampleRate != 48000 || header.Channels != 2 || header.BitsPerSample != 16 || header.Frames != 2400 {
		t.Fatalf("header = %+v", header)
	}

	raw, err := os.ReadFile(good)
	if err != nil {
		t.Fatal(err)
	}
	truncated := filepath.Join(dir, "truncated.wav")
	if err := os.WriteFile(truncated, raw[:len(raw)-100], 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadHeader(truncated); err == nil {
		t.Fatal("truncated WAV was accepted")
	}

	invalid := filepath.Join(dir, "invalid.wav")
	if err := os.WriteFile(invalid, []byte("not a wav file at all and long enough to pass size check"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadHeader(invalid); err == nil {
		t.Fatal("non-WAV file was accepted")
	}
}
