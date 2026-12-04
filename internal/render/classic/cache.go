//go:build !js

package classic

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	maxCachedResamplerFiles = 512
	pruneTargetFiles        = 384
)

var (
	resamplerCacheDirOverride string
	cachePruneMu              sync.Mutex
	cacheWritesSincePrune     int
)

func resamplerCacheDir() string {
	if resamplerCacheDirOverride != "" {
		return resamplerCacheDirOverride
	}
	return filepath.Join(os.TempDir(), "utautts-classic-cache")
}

func fileStamp(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return path
	}
	return fmt.Sprintf("%s|%d|%d", path, info.Size(), info.ModTime().UnixNano())
}

func resamplerDiskCacheKey(resamplerPath string, args resamplerArgs) string {
	h := sha256.New()
	fmt.Fprintf(h, "v1\x00%s\x00%s\x00%s", fileStamp(resamplerPath), fileStamp(args.input), args.cacheKey())
	return hex.EncodeToString(h.Sum(nil))
}

func lookupResamplerCache(cacheDir, key string) (string, bool) {
	if cacheDir == "" || key == "" {
		return "", false
	}
	path := filepath.Join(cacheDir, key+".wav")
	info, err := os.Stat(path)
	if err != nil || info.IsDir() || info.Size() == 0 {
		return "", false
	}
	now := time.Now()
	_ = os.Chtimes(path, now, now)
	return path, true
}

// storeResamplerCacheは一時出力WAVをキャッシュディレクトリへ原子的配置する。
// moresamplerの.llsm.tmpのように出力WAVの横に置かれたファイルも同じ名前で保存する。
func storeResamplerCache(cacheDir, key, tempOutput string) string {
	if cacheDir == "" || key == "" {
		return tempOutput
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return tempOutput
	}
	target := filepath.Join(cacheDir, key+".wav")
	for _, suffix := range sidecarSuffixes(tempOutput) {
		if err := copyFileAtomic(tempOutput+suffix, target+suffix); err != nil {
			return tempOutput
		}
	}
	if err := os.Rename(tempOutput, target); err != nil {
		// 並列ワーカーが同じキーを先に書き終えていた場合はそちらを使う。
		if info, statErr := os.Stat(target); statErr == nil && !info.IsDir() && info.Size() > 0 {
			_ = os.Remove(tempOutput)
			return target
		}
		// 異ドライブ間のリネーム失敗時はコピーでフォールバックする。
		if copyFileAtomic(tempOutput, target) != nil {
			return tempOutput
		}
		_ = os.Remove(tempOutput)
	}
	maybePruneResamplerCache(cacheDir)
	return target
}

// sidecarSuffixesは、pathの名前に続けて拡張子を足したファイル（例: .llsm.tmp）の追加部分を返す。
func sidecarSuffixes(path string) []string {
	dir, name := filepath.Split(path)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var suffixes []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasPrefix(entry.Name(), name+".") {
			suffixes = append(suffixes, entry.Name()[len(name):])
		}
	}
	return suffixes
}

func copyFileAtomic(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.tmp-%d", dst, time.Now().UnixNano())
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func maybePruneResamplerCache(cacheDir string) {
	cachePruneMu.Lock()
	cacheWritesSincePrune++
	shouldPrune := cacheWritesSincePrune >= 32
	if shouldPrune {
		cacheWritesSincePrune = 0
	}
	cachePruneMu.Unlock()
	if !shouldPrune {
		return
	}
	entries, err := os.ReadDir(cacheDir)
	if err != nil || len(entries) <= maxCachedResamplerFiles {
		return
	}
	type item struct {
		path    string
		modTime time.Time
	}
	files := make([]item, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".wav" {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			continue
		}
		files = append(files, item{path: filepath.Join(cacheDir, entry.Name()), modTime: info.ModTime()})
	}
	if len(files) <= maxCachedResamplerFiles {
		return
	}
	sort.Slice(files, func(i, j int) bool {
		return files[i].modTime.Before(files[j].modTime)
	})
	removeCount := len(files) - pruneTargetFiles
	for i := 0; i < removeCount; i++ {
		for _, suffix := range sidecarSuffixes(files[i].path) {
			_ = os.Remove(files[i].path + suffix)
		}
		_ = os.Remove(files[i].path)
	}
}
