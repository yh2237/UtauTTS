package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yh2237/audiodsp/wav"
)

func TestCompareParallelCalls(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	write := func(dir, id, tone string, pcm ...int16) {
		t.Helper()
		c := call{Source: "same input", Engine: "same tool", Args: []string{tone, "100", "", "50", "300", "60", "-300", "100", "0", "!120", "AE#44#"}}
		data, err := json.Marshal(c)
		if err != nil {
			t.Fatal(err)
		}
		stem := filepath.Join(dir, "unit-"+id)
		if err := os.WriteFile(stem+".json", data, 0600); err != nil {
			t.Fatal(err)
		}
		if err := wav.WriteFile(stem+".wav", &wav.PCM{SampleRate: 44100, Channels: 1, Data: pcm}); err != nil {
			t.Fatal(err)
		}
	}
	write(a, "1", "C4", 0, 1000)
	write(a, "2", "D4", 32767, 0)
	write(b, "1", "D4", 32767, 0)
	write(b, "2", "C4", 0, 1000)
	var out bytes.Buffer
	if diff, err := compare(&out, a, b); err != nil || diff {
		t.Fatalf("reordered calls: %v %s", err, out.String())
	}
	write(b, "1", "E4", -32768, 0, 80)
	out.Reset()
	if diff, err := compare(&out, a, b); err != nil || !diff {
		t.Fatalf("changed call: %v %s", err, out.String())
	}
	for _, want := range []string{`tone: "D4" / "E4"`, "overlap peak: 65535", "extra frames: 1, peak: 80"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q in %s", want, out.String())
		}
	}
}
