package refspeech

import (
	"testing"

	"github.com/yh2237/UtauIDX/speechpool"
)

func TestIndexSpecKeepsTone(t *testing.T) {
	entries := []speechpool.Entry{{Path: "a.wav"}}
	spec := indexSpec("bank", "soft", entries, []string{"D4"})
	if spec.BankRoot != "bank" || spec.Color != "soft" || spec.Tone != "D4" || len(spec.Entries) != 1 {
		t.Fatalf("spec=%+v", spec)
	}
}
