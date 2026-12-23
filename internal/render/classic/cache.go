//go:build !js

package classic

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/yh2237/UtauTTS/internal/wavfile"
)

const (
	maxCachedResamplerFiles = 512
	pruneTargetFiles        = 384
)

var (
	resamplerCacheDirOverride string
	cachePruneMu              sync.Mutex
	cacheWritesSincePrune     int
	cachePinned               = map[string]int{}
	cacheUseLocks             = map[string]*cacheUseLock{}
	digestMu                  sync.Mutex
	digestByStamp             = map[string]string{}
)

type cacheUseLock struct {
	file *os.File
	refs int
}

func resamplerCacheDir() string {
	if resamplerCacheDirOverride != "" {
		return resamplerCacheDirOverride
	}
	return filepath.Join(os.TempDir(), "utautts-classic-cache")
}

func fileStamp(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return path + "|missing"
	}
	return fmt.Sprintf("%s|%d|%d", path, info.Size(), info.ModTime().UnixNano())
}

// fileDigestは中身のハッシュを足した識別子。大きさと時刻が同じまま差し替えたファイルも見分ける。
// 同じ実行の中では大きさと時刻で覚えておき、読み直さない。
func fileDigest(path string) string {
	stamp := fileStamp(path)
	digestMu.Lock()
	cached, ok := digestByStamp[stamp]
	digestMu.Unlock()
	if ok {
		return cached
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return stamp
	}
	sum := sha256.Sum256(data)
	digest := stamp + "|" + hex.EncodeToString(sum[:])
	digestMu.Lock()
	digestByStamp[stamp] = digest
	digestMu.Unlock()
	return digest
}

// cacheKeysは、1回の描画の間だけフォルダの中身を覚えてキャッシュの鍵を作る。
type cacheKeys struct {
	dirs     map[string][]string
	suffixes map[string]bool
}

func newCacheKeys(files []string) *cacheKeys {
	suffixes := map[string]bool{"_hnsep": true}
	for _, suffix := range files {
		suffixes[suffix] = true
	}
	return &cacheKeys{dirs: map[string][]string{}, suffixes: suffixes}
}

func (c *cacheKeys) names(dir string) []string {
	if names, ok := c.dirs[dir]; ok {
		return names
	}
	entries, err := os.ReadDir(dir)
	var names []string
	if err == nil {
		for _, entry := range entries {
			if !entry.IsDir() {
				names = append(names, entry.Name())
			}
		}
	}
	c.dirs[dir] = names
	return names
}

// resamplerConfigExtsは、リサンプラーのフォルダで結果に関わる設定やライブラリ（moreconfig.txtなど）の拡張子。
var resamplerConfigExts = map[string]bool{
	".txt": true, ".ini": true, ".cfg": true, ".conf": true, ".json": true,
	".yaml": true, ".yml": true, ".dll": true, ".so": true, ".dylib": true,
}

// relatedStampsは、リサンプラーの設定と、入力WAVの解析ファイル（_wav.frq、desc.mrq、.llsmなど）の識別子。
func (c *cacheKeys) relatedStamps(resamplerPath, input string) []string {
	var stamps []string
	resamplerDir := filepath.Dir(resamplerPath)
	for _, name := range c.names(resamplerDir) {
		if resamplerConfigExts[strings.ToLower(filepath.Ext(name))] {
			stamps = append(stamps, fileStamp(filepath.Join(resamplerDir, name)))
		}
	}
	inputDir := filepath.Dir(input)
	inputName := filepath.Base(input)
	stem := strings.TrimSuffix(inputName, filepath.Ext(inputName))
	for _, name := range c.names(inputDir) {
		if name == inputName {
			continue
		}
		suffix, matches := strings.CutPrefix(name, stem)
		if matches && (c.suffixes[suffix] || strings.HasPrefix(suffix, "_wav.") || strings.HasPrefix(suffix, ".")) ||
			strings.EqualFold(name, "desc.mrq") {
			stamps = append(stamps, fileStamp(filepath.Join(inputDir, name)))
		}
	}
	return stamps
}

func (c *cacheKeys) key(resamplerPath string, args resamplerArgs) string {
	h := sha256.New()
	if !strings.EqualFold(filepath.Ext(args.input), ".wav") {
		io.WriteString(h, "audiodsp/audio-v1\x00")
	}
	fmt.Fprintf(h, "v3\x00%s\x00%s\x00%s", fileDigest(resamplerPath), fileDigest(args.input), args.cacheKey())
	if windowsTool(resamplerPath) {
		fmt.Fprintf(h, "\x00wine:%s\x00%s", os.Getenv("UTAUTTS_WINE"), os.Getenv("WINEPREFIX"))
	}
	for _, stamp := range c.relatedStamps(resamplerPath, args.input) {
		fmt.Fprintf(h, "\x00%s", stamp)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// pinCachedFileは、描画が使い終わるまで掃除で消さないファイルを登録する。返す関数で解除する。
func pinCachedFile(path string) func() {
	dir := filepath.Dir(path)
	cachePruneMu.Lock()
	cachePinned[path]++
	if lock := cacheUseLocks[dir]; lock != nil {
		lock.refs++
		cachePruneMu.Unlock()
		return func() { unpinCachedFile(path, dir, true) }
	}
	cachePruneMu.Unlock()

	file, err := openCacheLockFile(dir)
	if err != nil {
		return func() { unpinCachedFile(path, dir, false) }
	}
	locked, err := lockCacheFile(file, false, true)
	if err != nil || !locked {
		_ = file.Close()
		return func() { unpinCachedFile(path, dir, false) }
	}
	cachePruneMu.Lock()
	if existing := cacheUseLocks[dir]; existing != nil {
		existing.refs++
		cachePruneMu.Unlock()
		_ = unlockCacheFile(file)
		_ = file.Close()
	} else {
		cacheUseLocks[dir] = &cacheUseLock{file: file, refs: 1}
		cachePruneMu.Unlock()
	}
	return func() { unpinCachedFile(path, dir, true) }
}

func unpinCachedFile(path, dir string, lockHeld bool) {
	prune := false
	cachePruneMu.Lock()
	if cachePinned[path]--; cachePinned[path] <= 0 {
		delete(cachePinned, path)
	}
	if lockHeld {
		lock := cacheUseLocks[dir]
		if lock != nil {
			lock.refs--
			if lock.refs <= 0 {
				delete(cacheUseLocks, dir)
				_ = unlockCacheFile(lock.file)
				_ = lock.file.Close()
				prune = true
			}
		}
	}
	cachePruneMu.Unlock()
	if prune {
		maybePruneResamplerCache(dir)
	}
}

func lookupResamplerCache(cacheDir, key string) (string, bool) {
	if cacheDir == "" || key == "" {
		return "", false
	}
	path := filepath.Join(cacheDir, key+".wav")
	info, err := os.Stat(path)
	if err != nil || info.IsDir() || info.Size() == 0 || !usableCacheWAV(path) {
		return "", false
	}
	now := time.Now()
	_ = os.Chtimes(path, now, now)
	return path, true
}

func usableCacheWAV(path string) bool {
	header, err := wavfile.ReadHeader(path)
	return err == nil && header.SampleRate > 0 && header.Channels > 0 && header.Frames > 0
}

// storeResamplerCacheは一時出力WAVをキャッシュディレクトリへ原子的配置する。
// moresamplerの.llsm.tmpのように出力WAVの横に置かれたファイルも同じ名前で保存する。
func storeResamplerCache(cacheDir, key, tempOutput string) string {
	if cacheDir == "" || key == "" {
		return tempOutput
	}
	if !usableCacheWAV(tempOutput) {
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
	file, err := os.CreateTemp(filepath.Dir(dst), ".utautts-copy-*")
	if err != nil {
		return err
	}
	name := file.Name()
	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil {
		_ = os.Remove(name)
		if writeErr != nil {
			return writeErr
		}
		return closeErr
	}
	if err := os.Rename(name, dst); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}

func maybePruneResamplerCache(cacheDir string) {
	cachePruneMu.Lock()
	cacheWritesSincePrune++
	shouldPrune := cacheWritesSincePrune >= 32
	cachePruneMu.Unlock()
	if !shouldPrune {
		return
	}
	lockFile, err := openCacheLockFile(cacheDir)
	if err != nil {
		return
	}
	locked, err := lockCacheFile(lockFile, true, false)
	if err != nil || !locked {
		_ = lockFile.Close()
		return
	}
	defer func() {
		_ = unlockCacheFile(lockFile)
		_ = lockFile.Close()
	}()
	cachePruneMu.Lock()
	if cacheWritesSincePrune >= 32 {
		cacheWritesSincePrune = 0
	}
	cachePruneMu.Unlock()
	entries, err := os.ReadDir(cacheDir)
	if err != nil || len(entries) <= maxCachedResamplerFiles {
		return
	}
	type item struct {
		name    string
		path    string
		modTime time.Time
	}
	files := make([]item, 0, len(entries))
	sidecarsByBase := make(map[string][]string)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if filepath.Ext(name) == ".wav" {
			info, infoErr := entry.Info()
			if infoErr != nil {
				continue
			}
			files = append(files, item{name: name, path: filepath.Join(cacheDir, name), modTime: info.ModTime()})
			continue
		}
		if idx := strings.Index(name, ".wav."); idx >= 0 {
			base := name[:idx+4]
			sidecarsByBase[base] = append(sidecarsByBase[base], filepath.Join(cacheDir, name))
		}
	}
	if len(files) <= maxCachedResamplerFiles {
		return
	}
	sort.Slice(files, func(i, j int) bool {
		return files[i].modTime.Before(files[j].modTime)
	})
	removeCount := len(files) - pruneTargetFiles
	cachePruneMu.Lock()
	defer cachePruneMu.Unlock()
	for i := 0; i < len(files) && removeCount > 0; i++ {
		if cachePinned[files[i].path] > 0 {
			continue
		}
		for _, sidecar := range sidecarsByBase[files[i].name] {
			_ = os.Remove(sidecar)
		}
		_ = os.Remove(files[i].path)
		removeCount--
	}
}
