//go:build windows

package updatelock

import (
	"os"
	"os/exec"
	"testing"
)

func TestProcessAliveWindows(t *testing.T) {
	if !ProcessAlive(os.Getpid()) {
		t.Fatal("current process reported as not alive")
	}
	if ProcessAlive(0) || ProcessAlive(-1) {
		t.Fatal("non-positive pid reported as alive")
	}
	cmd := exec.Command("cmd", "/c", "exit", "0")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if ProcessAlive(cmd.Process.Pid) {
		t.Fatalf("exited process %d reported as alive", cmd.Process.Pid)
	}
}
