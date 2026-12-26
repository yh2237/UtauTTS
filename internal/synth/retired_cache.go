package synth

import (
	"errors"
	"os"
	"path/filepath"
)

var retiredCaches = []string{"reference-index", "english-reference"}

func RemoveRetiredCaches() error {
	base, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	return removeRetiredCaches(filepath.Join(base, "UtauTTS"))
}

func removeRetiredCaches(dir string) error {
	var err error
	for _, name := range retiredCaches {
		err = errors.Join(err, os.RemoveAll(filepath.Join(dir, name)))
	}
	return err
}
