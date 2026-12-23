//go:build windows

package updatelock

import (
	"syscall"
	"unsafe"
)

const (
	processQueryLimitedInformation = 0x1000
	stillActive                    = 259
)

var (
	kernel32DLL            = syscall.NewLazyDLL("kernel32.dll")
	procOpenProcess        = kernel32DLL.NewProc("OpenProcess")
	procGetExitCodeProcess = kernel32DLL.NewProc("GetExitCodeProcess")
)

func ProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	handle, _, openErr := procOpenProcess.Call(processQueryLimitedInformation, 0, uintptr(uint32(pid)))
	if handle == 0 {
		return openErr == syscall.ERROR_ACCESS_DENIED
	}
	defer syscall.CloseHandle(syscall.Handle(handle))

	var exitCode uint32
	ret, _, _ := procGetExitCodeProcess.Call(handle, uintptr(unsafe.Pointer(&exitCode)))
	if ret == 0 {
		return false
	}
	return exitCode == stillActive
}
