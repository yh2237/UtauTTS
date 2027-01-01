package sourceaudio

import (
	"container/list"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/yh2237/UtauTTS/internal/acoustic"
	"github.com/yh2237/audiodsp/wav"
)

type Source struct {
	PCM           *wav.PCM
	path          string
	size, modTime int64
	peakOnce      sync.Once
	peak          float64
}

func (s *Source) Frames() int { return len(s.PCM.Data) / s.PCM.Channels }

func (s *Source) Mono(start, end int) []float64 {
	channels := s.PCM.Channels
	return acoustic.Mono(&wav.PCM{Channels: channels, Data: s.PCM.Data[start*channels : end*channels]})
}

func (s *Source) Peak() float64 {
	s.peakOnce.Do(func() { s.peak = acoustic.PeakPCM(s.PCM) })
	return s.peak
}

// 同じ原音・同じ更新状態の初回読込を1回にまとめる。
type pendingLoad struct {
	size, modTime int64
	done          chan struct{}
	entry         *Source
	err           error
}

type cache struct {
	mu         sync.Mutex
	byPath     map[string]*list.Element
	loading    map[string]*pendingLoad
	order      *list.List
	bytes      int64
	maxBytes   int64
	generation uint64
}

func newCache(limit int64) *cache {
	return &cache{byPath: make(map[string]*list.Element), loading: make(map[string]*pendingLoad),
		order: list.New(), maxBytes: limit}
}

// 試験で読込の開始・完了を制御するために差し替える。
var readWavFile = readWav

func readWav(path string) (*wav.PCM, error) {
	pcm, err := wav.ReadFile(path)
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		return pcm, err
	}
	file, openErr := os.Open(path)
	if openErr != nil {
		return nil, err
	}
	defer file.Close()
	var size uint32
	if binary.Read(io.NewSectionReader(file, 4, 4), binary.LittleEndian, &size) != nil {
		return nil, err
	}
	if pcm, limitedErr := wav.Decode(io.LimitReader(file, int64(size)+8)); limitedErr == nil {
		return pcm, nil
	}
	return nil, err
}

var shared = newCache(256 << 20)

func Open(path string) (*Source, error) { return shared.load(path) }

func ReadWav(path string) (*wav.PCM, error) {
	source, err := shared.load(path)
	if err != nil {
		return nil, err
	}
	return source.PCM, nil
}

func ReadMono(path string) (*wav.PCM, []float64, error) {
	source, err := shared.load(path)
	if err != nil {
		return nil, nil, err
	}
	return source.PCM, source.Mono(0, source.Frames()), nil
}

func TrimmedMono(path string, offset, blank float64) (*wav.PCM, []float64, error) {
	source, err := shared.load(path)
	if err != nil {
		return nil, nil, err
	}
	start, end, err := TrimFrames(source.PCM, offset, blank)
	if err != nil {
		return nil, nil, err
	}
	pcm := source.PCM
	return &wav.PCM{SampleRate: pcm.SampleRate, Channels: pcm.Channels,
		Data: pcm.Data[start*pcm.Channels : end*pcm.Channels]}, source.Mono(start, end), nil
}

func Clear() {
	shared.mu.Lock()
	defer shared.mu.Unlock()
	shared.byPath = make(map[string]*list.Element)
	shared.order.Init()
	shared.bytes = 0
	// 消去前に始まった読込の結果は保持しない。
	shared.generation++
}

func (c *cache) remove(element *list.Element) {
	entry := element.Value.(*Source)
	c.bytes -= int64(len(entry.PCM.Data)) * 2
	delete(c.byPath, entry.path)
	c.order.Remove(element)
}

func (c *cache) evict() {
	for c.bytes > c.maxBytes && c.order.Len() > 0 {
		c.remove(c.order.Back())
	}
}

// ファイルの読込・復号はロックの外で行い、他の原音の取得を待たせない。
func (c *cache) load(path string) (*Source, error) {
	path = filepath.Clean(path)
	info, err := os.Stat(path)
	c.mu.Lock()
	if element, ok := c.byPath[path]; ok {
		entry := element.Value.(*Source)
		if err == nil && entry.size == info.Size() && entry.modTime == info.ModTime().UnixNano() {
			c.order.MoveToFront(element)
			c.mu.Unlock()
			return entry, nil
		}
		c.remove(element)
	}
	if err != nil {
		c.mu.Unlock()
		return nil, err
	}
	size, modTime := info.Size(), info.ModTime().UnixNano()
	if pending := c.loading[path]; pending != nil && pending.size == size && pending.modTime == modTime {
		c.mu.Unlock()
		<-pending.done
		return pending.entry, pending.err
	}
	pending := &pendingLoad{size: size, modTime: modTime, done: make(chan struct{})}
	c.loading[path] = pending
	generation := c.generation
	c.mu.Unlock()

	pcm, err := readSourcePCM(path)
	if err == nil && (pcm == nil || pcm.Channels <= 0 || pcm.SampleRate <= 0) {
		err = errors.New("invalid pcm format")
	}
	if err == nil {
		pending.entry = &Source{PCM: pcm, path: path, size: size, modTime: modTime}
	}
	pending.err = err

	c.mu.Lock()
	current := c.loading[path] == pending
	if current {
		delete(c.loading, path)
	}
	if err == nil && current && generation == c.generation {
		if element, ok := c.byPath[path]; ok {
			c.remove(element)
		}
		c.byPath[path] = c.order.PushFront(pending.entry)
		c.bytes += int64(len(pcm.Data)) * 2
		c.evict()
	}
	c.mu.Unlock()
	close(pending.done)
	return pending.entry, pending.err
}
