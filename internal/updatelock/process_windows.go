//go:build windows

package updatelock

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

func ProcessAlive(pid int) bool {
	out, err := exec.Command("tasklist", "/FI", fmt.Sprintf("PID eq %d", pid), "/NH").CombinedOutput()
	if err != nil {
		return false
	}
	pidText := strconv.Itoa(pid)
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[1] == pidText {
			return true
		}
	}
	return false
}
