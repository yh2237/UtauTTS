package main

import (
	"archive/zip"
	"compress/flate"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var errRangeUnsupported = errors.New("server does not support range requests")

const remoteBlockSize = 64 << 10

type remoteZip struct {
	client *http.Client
	source string
	url    string
	size   int64
	blocks []remoteBlock
}

type remoteBlock struct {
	offset int64
	data   []byte
}

func openRemoteZip(client *http.Client, source string) (*remoteZip, error) {
	remote := &remoteZip{client: client, source: source}
	if err := remote.resolve(); err != nil {
		return nil, err
	}
	return remote, nil
}

func (r *remoteZip) resolve() error {
	response, err := r.get(r.source, 0, 1)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, response.Body)
	total, err := contentRangeTotal(response, 0)
	if err != nil {
		return err
	}
	if r.size != 0 && total != r.size {
		return fmt.Errorf("remote archive size changed from %d to %d", r.size, total)
	}
	r.size = total
	r.url = response.Request.URL.String()
	return nil
}

func (r *remoteZip) get(url string, start, end int64) (*http.Response, error) {
	request, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "UtauTTS-updater")
	request.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end-1))
	response, err := r.client.Do(request)
	if err != nil {
		return nil, err
	}
	switch response.StatusCode {
	case http.StatusPartialContent:
		return response, nil
	case http.StatusOK:
		response.Body.Close()
		return nil, errRangeUnsupported
	default:
		response.Body.Close()
		return nil, fmt.Errorf("range request returned %s", response.Status)
	}
}

func contentRangeTotal(response *http.Response, start int64) (int64, error) {
	value := response.Header.Get("Content-Range")
	var first, last, total int64
	if _, err := fmt.Sscanf(value, "bytes %d-%d/%d", &first, &last, &total); err != nil {
		return 0, fmt.Errorf("invalid Content-Range %q", value)
	}
	if first != start || total <= 0 {
		return 0, fmt.Errorf("unexpected Content-Range %q", value)
	}
	return total, nil
}

func (r *remoteZip) openRange(start, end int64) (io.ReadCloser, error) {
	response, err := r.get(r.url, start, end)
	if err != nil && !errors.Is(err, errRangeUnsupported) {
		if resolveErr := r.resolve(); resolveErr != nil {
			return nil, err
		}
		response, err = r.get(r.url, start, end)
	}
	if err != nil {
		return nil, err
	}
	if _, err := contentRangeTotal(response, start); err != nil {
		response.Body.Close()
		return nil, err
	}
	return response.Body, nil
}

func (r *remoteZip) ReadAt(p []byte, off int64) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if off < 0 || off >= r.size {
		return 0, io.EOF
	}
	end := min(off+int64(len(p)), r.size)
	var short error
	if end-off < int64(len(p)) {
		short = io.EOF
	}
	for _, block := range r.blocks {
		if off >= block.offset && end <= block.offset+int64(len(block.data)) {
			return copy(p, block.data[off-block.offset:end-block.offset]), short
		}
	}
	fetchEnd := max(end, min(r.size, off+remoteBlockSize))
	body, err := r.openRange(off, fetchEnd)
	if err != nil {
		return 0, err
	}
	data := make([]byte, fetchEnd-off)
	_, err = io.ReadFull(body, data)
	body.Close()
	if err != nil {
		return 0, err
	}
	r.blocks = append(r.blocks, remoteBlock{offset: off, data: data})
	if len(r.blocks) > 8 {
		r.blocks = r.blocks[1:]
	}
	return copy(p, data[:end-off]), short
}

type deltaEntry struct {
	file  *zip.File
	rel   string
	local string
	stage string
}

func runPrepare(target, url string, preserve []string) error {
	absolute, err := filepath.Abs(target)
	if err != nil {
		return err
	}
	if info, err := os.Stat(absolute); err != nil || !info.IsDir() {
		return fmt.Errorf("target directory is not a directory: %s", absolute)
	}
	client := &http.Client{Timeout: 20 * time.Minute}
	return prepareDelta(client, absolute, url, preserve, func(done, total int64) {
		fmt.Printf("progress %d %d\n", done, total)
	})
}

func prepareDelta(client *http.Client, target, url string, preserve []string, progress func(done, total int64)) error {
	logf("preparing delta update from %s", url)
	started := time.Now()
	remote, err := openRemoteZip(client, url)
	if err != nil {
		return err
	}
	archive, err := zip.NewReader(remote, remote.size)
	if err != nil {
		return fmt.Errorf("read remote zip directory: %w", err)
	}
	prefix, err := packageRootPrefix(archive.File)
	if err != nil {
		return err
	}
	preserved := make([]string, 0, len(preserve))
	for _, rel := range preserve {
		clean, err := safePreservePath(rel)
		if err != nil {
			return err
		}
		preserved = append(preserved, filepath.ToSlash(clean))
	}

	stage := target + ".stage"
	if err := os.RemoveAll(stage); err != nil {
		return err
	}
	fail := func(err error) error {
		_ = os.RemoveAll(stage)
		return err
	}
	if err := os.MkdirAll(stage, 0o755); err != nil {
		return fail(err)
	}

	var reuse, fetch []deltaEntry
	var fetchBytes int64
	for _, file := range archive.File {
		name := strings.ReplaceAll(file.Name, "\\", "/")
		rel := strings.TrimSuffix(strings.TrimPrefix(name, prefix), "/")
		if rel == "" {
			continue
		}
		entry := deltaEntry{file: file, rel: rel}
		if entry.stage, err = joinInside(stage, rel); err != nil {
			return fail(err)
		}
		if entry.local, err = joinInside(target, rel); err != nil {
			return fail(err)
		}
		if file.FileInfo().IsDir() || strings.HasSuffix(name, "/") {
			if err := ensureDir(entry.stage); err != nil {
				return fail(err)
			}
			continue
		}
		if file.Mode()&os.ModeSymlink == 0 {
			if underAny(rel, preserved) && !preservedModelPath(rel, preserved) {
				if _, err := os.Lstat(entry.local); err == nil {
					continue
				}
			} else if same, err := sameLocalFile(entry.local, file); err != nil {
				return fail(err)
			} else if same {
				reuse = append(reuse, entry)
				continue
			}
		}
		fetch = append(fetch, entry)
		fetchBytes += int64(file.CompressedSize64)
	}
	logf("delta plan: %d entries, reuse %d, fetch %d (%d bytes of %d) in %s",
		len(archive.File), len(reuse), len(fetch), fetchBytes, remote.size, time.Since(started).Round(time.Millisecond))

	for _, entry := range reuse {
		if err := linkOrCopy(entry.local, entry.stage, entryMode(entry.file)); err != nil {
			return fail(err)
		}
	}
	var done int64
	lastReport := time.Time{}
	report := func(force bool) {
		if force || time.Since(lastReport) >= 200*time.Millisecond {
			progress(done, fetchBytes)
			lastReport = time.Now()
		}
	}
	report(true)
	for _, entry := range fetch {
		if entry.file.Mode()&os.ModeSymlink != 0 {
			if err := extractSymlinkEntry(entry.file, stage, entry.stage); err != nil {
				return fail(err)
			}
		} else if err := fetchEntry(remote, entry.file, entry.stage, func(n int) {
			done += int64(n)
			report(false)
		}); err != nil {
			return fail(fmt.Errorf("fetch %s: %w", entry.rel, err))
		}
	}
	done = fetchBytes
	report(true)
	if !packageLooksValid(stage) {
		return fail(fmt.Errorf("prepared stage does not look like a UtauTTS package: %s", stage))
	}
	logf("delta update prepared in %s", time.Since(started).Round(time.Millisecond))
	return nil
}

func packageRootPrefix(files []*zip.File) (string, error) {
	names := make(map[string]bool, len(files))
	for _, file := range files {
		name := strings.ReplaceAll(file.Name, "\\", "/")
		if !file.FileInfo().IsDir() && !strings.HasSuffix(name, "/") {
			names[name] = true
		}
	}
	markers := []string{"app/utautts-gui.exe", "utautts.exe", "utautts"}
	hasMarker := func(prefix string) bool {
		for _, marker := range markers {
			if names[prefix+marker] {
				return true
			}
		}
		return false
	}
	if hasMarker("") {
		return "", nil
	}
	root := ""
	for name := range names {
		first, _, found := strings.Cut(name, "/")
		if !found || (root != "" && first != root) {
			root = ""
			break
		}
		root = first
	}
	if root != "" && hasMarker(root+"/") {
		return root + "/", nil
	}
	return "", errors.New("remote archive does not look like a UtauTTS package")
}

func joinInside(root, rel string) (string, error) {
	joined := filepath.Join(root, filepath.FromSlash(rel))
	if joined == root || !strings.HasPrefix(joined, root+string(os.PathSeparator)) {
		return "", fmt.Errorf("zip entry escapes destination: %s", rel)
	}
	return joined, nil
}

func underAny(rel string, roots []string) bool {
	for _, root := range roots {
		if rel == root || strings.HasPrefix(rel, root+"/") {
			return true
		}
	}
	return false
}

// preservedModelPathは、models配下が「ユーザーモデルのみ引き継ぎ、同梱モデルは更新する」
// 対象かどうかを返す。models配下のアーカイブ項目は常に新しい内容を取り込む。
func preservedModelPath(rel string, roots []string) bool {
	return containsRoot(roots, "models") && (rel == "models" || strings.HasPrefix(rel, "models/"))
}

func containsRoot(roots []string, target string) bool {
	for _, root := range roots {
		if root == target {
			return true
		}
	}
	return false
}

func sameLocalFile(local string, file *zip.File) (bool, error) {
	info, err := os.Lstat(local)
	if err != nil || !info.Mode().IsRegular() || uint64(info.Size()) != file.UncompressedSize64 {
		return false, nil
	}
	in, err := os.Open(local)
	if err != nil {
		return false, err
	}
	defer in.Close()
	hash := crc32.NewIEEE()
	if _, err := io.Copy(hash, in); err != nil {
		return false, err
	}
	return hash.Sum32() == file.CRC32, nil
}

func entryMode(file *zip.File) os.FileMode {
	if mode := file.Mode().Perm(); mode != 0 {
		return mode
	}
	return 0o644
}

func linkOrCopy(source, destination string, mode os.FileMode) error {
	if err := ensureDir(filepath.Dir(destination)); err != nil {
		return err
	}
	if err := os.Link(source, destination); err != nil {
		return copyFile(source, destination, mode)
	}
	return os.Chmod(destination, mode)
}

type countingReader struct {
	reader io.Reader
	count  func(int)
}

func (c countingReader) Read(p []byte) (int, error) {
	n, err := c.reader.Read(p)
	if n > 0 {
		c.count(n)
	}
	return n, err
}

func fetchEntry(remote *remoteZip, file *zip.File, destination string, count func(int)) error {
	if err := ensureDir(filepath.Dir(destination)); err != nil {
		return err
	}
	if err := removeExistingEntry(destination); err != nil {
		return err
	}
	mode := entryMode(file)
	out, err := os.OpenFile(destination, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	written, crc, copyErr := writeEntryData(remote, file, out, count)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if uint64(written) != file.UncompressedSize64 || crc != file.CRC32 {
		return fmt.Errorf("downloaded data does not match the archive (size %d, crc %08x)", written, crc)
	}
	return os.Chmod(destination, mode)
}

func writeEntryData(remote *remoteZip, file *zip.File, out io.Writer, count func(int)) (int64, uint32, error) {
	hash := crc32.NewIEEE()
	if file.CompressedSize64 == 0 {
		return 0, hash.Sum32(), nil
	}
	offset, err := file.DataOffset()
	if err != nil {
		return 0, 0, err
	}
	body, err := remote.openRange(offset, offset+int64(file.CompressedSize64))
	if err != nil {
		return 0, 0, err
	}
	defer body.Close()
	var reader io.Reader = countingReader{reader: io.LimitReader(body, int64(file.CompressedSize64)), count: count}
	switch file.Method {
	case zip.Store:
	case zip.Deflate:
		inflater := flate.NewReader(reader)
		defer inflater.Close()
		reader = inflater
	default:
		return 0, 0, fmt.Errorf("unsupported compression method %d", file.Method)
	}
	written, err := io.Copy(io.MultiWriter(out, hash), reader)
	return written, hash.Sum32(), err
}
