package toolutil

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestUnderOut(t *testing.T) {
	tests := []struct {
		path string
		want bool
	}{
		{"out", true},
		{"out/model.json", true},
		{"out2/model.json", false},
		{"models/model.json", false},
		{"../out/model.json", false},
	}
	for _, test := range tests {
		if got := UnderOut(test.path); got != test.want {
			t.Errorf("UnderOut(%q) = %v, want %v", test.path, got, test.want)
		}
	}
	if UnderOutChild("out") || !UnderOutChild("out/model.json") {
		t.Error("UnderOutChild must accept only paths below out")
	}
}

func TestScanJSONL(t *testing.T) {
	data := []byte("\ufeff{\"id\":\"a\"}\n\n  \n{\"id\":\"b\"}\n")
	path := filepath.Join(t.TempDir(), "data.jsonl")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	for _, scan := range []func(func([]byte) error) error{
		func(handle func([]byte) error) error { return ScanJSONLBytes(data, handle) },
		func(handle func([]byte) error) error { return ScanJSONL(path, handle) },
	} {
		var ids []string
		if err := scan(func(line []byte) error {
			ids = append(ids, string(line))
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if len(ids) != 2 || ids[0] != "{\"id\":\"a\"}" || ids[1] != "{\"id\":\"b\"}" {
			t.Fatalf("lines = %q", ids)
		}
	}

	failure := errors.New("callback failed")
	calls := 0
	err := ScanJSONLBytes([]byte("first\nsecond\n"), func([]byte) error {
		calls++
		return failure
	})
	if !errors.Is(err, failure) || calls != 1 {
		t.Fatalf("callback error=%v calls=%d", err, calls)
	}
	if err := ScanJSONLBytes(bytes.Repeat([]byte("x"), maxJSONLLineBytes+1), func([]byte) error {
		t.Fatal("oversized line reached callback")
		return nil
	}); err == nil {
		t.Fatal("oversized line was accepted")
	}
}
