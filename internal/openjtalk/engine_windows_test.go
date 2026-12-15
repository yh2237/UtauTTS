//go:build windows

package openjtalk

import "testing"

func TestMecabPathKeepsASCIIAndRejectsUnconvertiblePath(t *testing.T) {
	path, err := mecabPath(`C:\UtauTTS\dic`)
	if err != nil || path != `C:\UtauTTS\dic` {
		t.Fatalf("ASCII path = %q, %v", path, err)
	}
	if _, err := mecabPath("C:\\辞書\x00path"); err == nil {
		t.Fatal("unconvertible path containing NUL was accepted")
	}
}
