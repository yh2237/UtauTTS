//go:build !js

package classic

import (
	"testing"

	"github.com/yh2237/UtauTTS/internal/render/flags"
)

func TestMoresamplerProfileSplitsEb(t *testing.T) {
	// Moresampler (e + b を持つが eb は持たない) では "eb10" が "e" + "b10" になる。
	moreDescs, ok := builtinProfile("moresampler.exe")
	if !ok {
		t.Fatal("expected moresampler profile")
	}
	moreFS := flags.ParseWithDescriptors("eb10", moreDescs)
	if len(moreFS.Entries) != 2 || moreFS.Entries[0].Key != "e" || moreFS.Entries[0].HasValue || moreFS.Entries[1].Key != "b" || moreFS.Entries[1].Value != 10 {
		t.Fatalf("moresampler eb10 parse = %+v, want [e, b10]", moreFS.Entries)
	}
}
