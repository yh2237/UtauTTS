//go:build windows

package classic

import (
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

const (
	lockFileFailImmediately = 0x00000001
	lockFileExclusiveLock   = 0x00000002
)

var (
	kernel32DLL       = syscall.NewLazyDLL("kernel32.dll")
	lockFileExProc    = kernel32DLL.NewProc("LockFileEx")
	unlockFileExProc  = kernel32DLL.NewProc("UnlockFileEx")
	cacheLockFileName = ".cache.lock"
)

func openCacheLockFile(cacheDir string) (*os.File, error) {
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(filepath.Join(cacheDir, cacheLockFileName), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if info, statErr := file.Stat(); statErr == nil && info.Size() == 0 {
		_, _ = file.WriteAt([]byte{0}, 0)
	}
	return file, nil
}

func lockCacheFile(file *os.File, exclusive, wait bool) (bool, error) {
	flags := uintptr(0)
	if exclusive {
		flags |= lockFileExclusiveLock
	}
	if !wait {
		flags |= lockFileFailImmediately
	}
	var overlapped syscall.Overlapped
	result, _, callErr := lockFileExProc.Call(file.Fd(), flags, 0, 1, 0, uintptr(unsafe.Pointer(&overlapped)))
	if result == 0 {
		if !wait {
			return false, nil
		}
		if callErr != nil {
			return false, callErr
		}
		return false, syscall.EINVAL
	}
	return true, nil
}

func unlockCacheFile(file *os.File) error {
	var overlapped syscall.Overlapped
	result, _, callErr := unlockFileExProc.Call(file.Fd(), 0, 1, 0, uintptr(unsafe.Pointer(&overlapped)))
	if result == 0 {
		if callErr != nil {
			return callErr
		}
		return syscall.EINVAL
	}
	return nil
}
