//go:build !js

package classic

import "testing"

func TestXXH32(t *testing.T) {
	for input, want := range map[string]uint32{
		"":    0x02cc5d05,
		"a":   0x550d7456,
		"abc": 0x32d153ff,
		"Nobody inspects the spammish repetition": 0xe2293b2f,
	} {
		if got := xxh32([]byte(input)); got != want {
			t.Errorf("xxh32(%q) = %08x, want %08x", input, got, want)
		}
	}
}
