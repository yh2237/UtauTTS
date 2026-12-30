package en

import (
	"bytes"
	"compress/gzip"
	"io"
	"sort"
	"sync"
)

type sortedText struct {
	gzipped []byte
	key     func(line []byte) []byte
	once    sync.Once
	text    []byte
	err     error
}

const sortedPrefix = 4

func (t *sortedText) find(word string) ([]byte, error) {
	t.once.Do(func() { t.text, t.err = gunzip(t.gzipped) })
	if t.err != nil {
		return nil, t.err
	}
	prefix := word[:min(sortedPrefix, len(word))]
	compare := func(key []byte) int { return bytes.Compare(key[:min(sortedPrefix, len(key))], []byte(prefix)) }
	at := sort.Search(len(t.text), func(i int) bool { return compare(t.keyBefore(i)) >= 0 })
	for text := t.text[at:]; len(text) > 0; {
		line, rest, _ := bytes.Cut(text, []byte{'\n'})
		if key := t.key(line); key != nil {
			if string(key) == word {
				return text, nil
			}
			if compare(key) > 0 {
				break
			}
		}
		text = rest
	}
	return nil, nil
}

func (t *sortedText) keyBefore(at int) []byte {
	for {
		start := bytes.LastIndexByte(t.text[:at], '\n') + 1
		line, _, _ := bytes.Cut(t.text[start:], []byte{'\n'})
		if key := t.key(line); key != nil || start == 0 {
			return key
		}
		at = start - 1
	}
}

func gunzip(data []byte) ([]byte, error) {
	reader, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(reader)
}
