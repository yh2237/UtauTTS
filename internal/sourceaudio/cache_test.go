package sourceaudio

import (
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/yh2237/UtauTTS/internal/acoustic"
	"github.com/yh2237/UtauTTS/internal/wavfile"
	"github.com/yh2237/audiodsp/wav"
)

func writeFixture(t *testing.T, path string, value int16) *wav.PCM {
	t.Helper()
	pcm := &wav.PCM{SampleRate: 1000, Channels: 2, Data: make([]int16, 200)}
	for i := range pcm.Data {
		pcm.Data[i] = value + int16(i%2)
	}
	if err := wavfile.Write(path, pcm); err != nil {
		t.Fatal(err)
	}
	return pcm
}

func TestSharedSourceTrimMatchesIndependentConversionAndDoesNotMutate(t *testing.T) {
	Clear()
	t.Cleanup(Clear)
	path := filepath.Join(t.TempDir(), "source.wav")
	original := writeFixture(t, path, -1)
	want, err := TrimPCM(original, 10, -30)
	if err != nil {
		t.Fatal(err)
	}
	got, wave, err := TrimmedMono(path, 10, -30)
	if err != nil || !reflect.DeepEqual(got, want) || !reflect.DeepEqual(wave, acoustic.Mono(want)) {
		t.Fatalf("trim/float channel mixing changed: %v, %v", got, err)
	}
	source, err := Open(path)
	if err != nil || source.Peak() != acoustic.Peak(source.Mono(0, source.Frames())) {
		t.Fatal("peak differs from the mono conversion")
	}
	copyPCM, err := TrimPCM(got, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	copyPCM.Data[0] = 30000
	raw, err := ReadWav(path)
	if err != nil || !reflect.DeepEqual(raw, original) {
		t.Fatal("owned trim modified the shared source")
	}
}

func TestReadWavIgnoresBytesAfterRIFF(t *testing.T) {
	Clear()
	t.Cleanup(Clear)
	path := filepath.Join(t.TempDir(), "source.wav")
	want := writeFixture(t, path, 100)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(data, 1, 2, 3, 4, 5, 6, 7, 8), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadWav(path); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%v %v", got, err)
	}
	if err := os.WriteFile(path, data[:len(data)-8], 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadWav(path); err == nil {
		t.Fatal("read a truncated file")
	}
}

func TestCacheInvalidatesModifiedDeletedAndClearedSources(t *testing.T) {
	Clear()
	t.Cleanup(Clear)
	path := filepath.Join(t.TempDir(), "source.wav")
	writeFixture(t, path, 100)
	first, mono, err := ReadMono(path)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, path, 200)
	stamp := info.ModTime().Add(2 * time.Second)
	if err := os.Chtimes(path, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	second, secondMono, err := ReadMono(path)
	if err != nil || first == second || second.Data[0] != 200 || mono[0] == secondMono[0] {
		t.Fatal("same-size replacement did not invalidate raw and mono data")
	}
	Clear()
	third, err := ReadWav(path)
	if err != nil || third == second {
		t.Fatal("clear retained the source")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadWav(path); err == nil {
		t.Fatal("deleted source remained readable")
	}
}

func TestCacheEvictsOldSources(t *testing.T) {
	path := filepath.Join(t.TempDir(), "source.wav")
	writeFixture(t, path, 100)
	c := newCache(400)
	if _, err := c.load(path); err != nil {
		t.Fatal(err)
	}
	if c.bytes != 400 || c.order.Len() != 1 {
		t.Fatalf("bytes=%d entries=%d", c.bytes, c.order.Len())
	}
	c.maxBytes = 399
	c.evict()
	if c.bytes != 0 || c.order.Len() != 0 {
		t.Fatal("source over the limit was kept")
	}
}

// 読込を止めた状態で、同じ原音の共有・他の原音の取得・消去を確認する。
func blockReads(t *testing.T) (started chan string, release chan struct{}, calls *int, mu *sync.Mutex) {
	t.Helper()
	started = make(chan string, 16)
	release = make(chan struct{})
	calls = new(int)
	mu = new(sync.Mutex)
	original := readWavFile
	readWavFile = func(path string) (*wav.PCM, error) {
		mu.Lock()
		*calls++
		mu.Unlock()
		started <- path
		<-release
		return original(path)
	}
	t.Cleanup(func() { readWavFile = original })
	return
}

func TestCacheSharesInFlightLoadOfSameSource(t *testing.T) {
	path := filepath.Join(t.TempDir(), "source.wav")
	writeFixture(t, path, 100)
	c := newCache(1 << 20)
	started, release, calls, mu := blockReads(t)
	results := make(chan *Source, 4)
	for i := 0; i < 4; i++ {
		go func() {
			source, err := c.load(path)
			if err != nil {
				t.Error(err)
			}
			results <- source
		}()
	}
	<-started
	time.Sleep(20 * time.Millisecond)
	close(release)
	first := <-results
	for i := 1; i < 4; i++ {
		if <-results != first {
			t.Fatal("concurrent loads returned different arrays")
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if *calls != 1 || c.bytes != 400 {
		t.Fatalf("calls=%d bytes=%d", *calls, c.bytes)
	}
}

func TestCacheHitDoesNotWaitForOtherLoad(t *testing.T) {
	dir := t.TempDir()
	cached, slow := filepath.Join(dir, "cached.wav"), filepath.Join(dir, "slow.wav")
	writeFixture(t, cached, 100)
	writeFixture(t, slow, 200)
	c := newCache(1 << 20)
	if _, err := c.load(cached); err != nil {
		t.Fatal(err)
	}
	started, release, _, _ := blockReads(t)
	done := make(chan error, 1)
	go func() {
		_, err := c.load(slow)
		done <- err
	}()
	<-started
	hit := make(chan error, 1)
	go func() {
		_, err := c.load(cached)
		hit <- err
	}()
	select {
	case err := <-hit:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cached source waited for another file")
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if c.order.Len() != 2 {
		t.Fatalf("entries=%d", c.order.Len())
	}
}

func TestClearDropsLoadStartedBeforeClear(t *testing.T) {
	Clear()
	t.Cleanup(Clear)
	path := filepath.Join(t.TempDir(), "source.wav")
	writeFixture(t, path, 100)
	started, release, _, _ := blockReads(t)
	done := make(chan error, 1)
	go func() {
		_, err := ReadWav(path)
		done <- err
	}()
	<-started
	Clear()
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	shared.mu.Lock()
	entries, bytes := shared.order.Len(), shared.bytes
	shared.mu.Unlock()
	if entries != 0 || bytes != 0 {
		t.Fatalf("load from before Clear was retained: entries=%d bytes=%d", entries, bytes)
	}
}

func TestFailedLoadIsNotCachedAndIsRetried(t *testing.T) {
	path := filepath.Join(t.TempDir(), "broken.wav")
	if err := os.WriteFile(path, []byte("not a wav"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := newCache(1 << 20)
	if _, err := c.load(path); err == nil {
		t.Fatal("broken file was decoded")
	}
	if c.order.Len() != 0 || len(c.loading) != 0 {
		t.Fatal("failed load left cache state")
	}
	writeFixture(t, path, 100)
	stamp := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(path, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	if _, err := c.load(path); err != nil {
		t.Fatal(err)
	}
}

func TestOlderLoadDoesNotReplaceNewerEntry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "source.wav")
	writeFixture(t, path, 100)
	c := newCache(1 << 20)
	started, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	original := readWavFile
	readWavFile = func(path string) (*wav.PCM, error) {
		first := false
		once.Do(func() { first = true })
		if first {
			close(started)
			<-release
		}
		return original(path)
	}
	t.Cleanup(func() { readWavFile = original })
	older := make(chan error, 1)
	go func() {
		_, err := c.load(path)
		older <- err
	}()
	<-started
	writeFixture(t, path, 300)
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
	if _, err := c.load(path); err != nil {
		t.Fatal(err)
	}
	close(release)
	if err := <-older; err != nil {
		t.Fatal(err)
	}
	c.mu.Lock()
	entry := c.byPath[path].Value.(*Source)
	c.mu.Unlock()
	if entry.modTime != later.UnixNano() {
		t.Fatal("the load that started before the file changed replaced the newer entry")
	}
}
