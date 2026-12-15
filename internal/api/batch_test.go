package api

import "testing"

func TestBatchFileNameKeepsOnlyTheFileName(t *testing.T) {
	for name, want := range map[string]string{
		"first.wav":        "first.wav",
		"dir/second.wav":   "second.wav",
		`..\evil.wav`:      "evil.wav",
		`C:\Windows\x.wav`: "x.wav",
		"":                 "",
	} {
		if got, ok := batchFileName(name); !ok || got != want {
			t.Errorf("batchFileName(%q) = %q, %t, want %q", name, got, ok, want)
		}
	}
	for _, name := range []string{
		"C:drive.wav", "..", "a/..", "nul\x00byte.wav", "CON", "con.wav", "a.", "a ", "a?.wav", "a*.wav", "a\x01b.wav",
	} {
		if got, ok := batchFileName(name); ok {
			t.Errorf("batchFileName(%q) = %q, true, want rejected", name, got)
		}
	}
}
