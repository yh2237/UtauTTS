//go:build unix && !js

package classic

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

const cacheLockFileName = ".cache.lock"

func openCacheLockFile(cacheDir string) (*os.File, error) {
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return nil, err
	}
	return os.OpenFile(filepath.Join(cacheDir, cacheLockFileName), os.O_CREATE|os.O_RDWR, 0o600)
}

func lockCacheFile(file *os.File, exclusive, wait bool) (bool, error) {
	how := syscall.LOCK_SH
	if exclusive {
		how = syscall.LOCK_EX
	}
	if !wait {
		how |= syscall.LOCK_NB
	}
	for {
		err := syscall.Flock(int(file.Fd()), how)
		if err == nil {
			return true, nil
		}
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if !wait && (errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN)) {
			return false, nil
		}
		return false, err
	}
}

func unlockCacheFile(file *os.File) error {
	return syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
}
