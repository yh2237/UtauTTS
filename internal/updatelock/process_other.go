//go:build !windows

package updatelock

import "syscall"

func ProcessAlive(pid int) bool {
	return syscall.Kill(pid, 0) == nil
}
