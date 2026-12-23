package sidecar

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/transform"
)

func TestWriteEncodesShiftJIS(t *testing.T) {
	directory := t.TempDir()
	if err := Write(filepath.Join(directory, "voice.wav"), Options{
		WriteText: true, Encoding: EncodingShiftJIS, Text: "テスト音源",
	}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(directory, "voice.txt"))
	if err != nil {
		t.Fatal(err)
	}
	decoded, _, err := transform.Bytes(japanese.ShiftJIS.NewDecoder(), data)
	if err != nil || string(decoded) != "テスト音源\n" {
		t.Fatalf("unexpected Shift_JIS text: %q, %v", decoded, err)
	}
}
