package refspeech

import (
	"testing"

	idxservice "github.com/yh2237/UtauIDX/service"
	"github.com/yh2237/UtauIDX/speechpool"
)

func TestIndexSpecKeepsTone(t *testing.T) {
	entries := []speechpool.Entry{{Path: "a.wav"}}
	spec := indexSpec("bank", "soft", entries, []string{"D4"})
	if spec.BankRoot != "bank" || spec.Color != "soft" || spec.Tone != "D4" || len(spec.Entries) != 1 {
		t.Fatalf("spec=%+v", spec)
	}
}

func TestStatusFromJob(t *testing.T) {
	for _, tc := range []struct {
		state idxservice.State
		want  IndexState
	}{
		{idxservice.StateQueued, IndexBuilding},
		{idxservice.StateBuilding, IndexBuilding},
		{idxservice.StateReady, IndexReady},
		{idxservice.StateFailed, IndexFailed},
		{idxservice.StateCanceled, IndexFailed},
	} {
		got := statusFromJob(idxservice.Job{State: tc.state, Progress: 0.5, Error: "error"})
		if got.State != tc.want || got.Progress != 0.5 || got.Error != "error" {
			t.Fatalf("status=%+v", got)
		}
	}
}
