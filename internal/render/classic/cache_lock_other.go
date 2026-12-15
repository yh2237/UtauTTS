//go:build !windows && !unix && !js

package classic

import (
	"os"
	"path/filepath"
)

const cacheLockFileName = ".cache.lock"

func openCacheLockFile(cacheDir string) (*os.File, error) {
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return nil, err
	}
	return os.OpenFile(filepath.Join(cacheDir, cacheLockFileName), os.O_CREATE|os.O_RDWR, 0o600)
}

func lockCacheFile(*os.File, bool, bool) (bool, error) { return true, nil }

func unlockCacheFile(*os.File) error { return nil }
