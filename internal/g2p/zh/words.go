package zh

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"math"
	"strconv"
	"strings"
	"sync"
	"unicode"
)

//go:embed lexicon/words.txt.gz
var compressedWords []byte

type wordList struct {
	entries  map[string]wordEntry
	total    float64
	maxRunes int
}

type wordEntry struct {
	count   float64
	reading string
}

var chineseWordList = sync.OnceValues(func() (*wordList, error) {
	reader, err := gzip.NewReader(bytes.NewReader(compressedWords))
	if err != nil {
		return nil, err
	}
	list := &wordList{entries: make(map[string]wordEntry, 160000)}
	scanner := bufio.NewScanner(reader)
	for scanner.Scan() {
		word, rest, _ := strings.Cut(scanner.Text(), "\t")
		value, reading, _ := strings.Cut(rest, "\t")
		count, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return nil, err
		}
		list.entries[word] = wordEntry{count: count, reading: reading}
		list.total += count
		list.maxRunes = max(list.maxRunes, len([]rune(word)))
	}
	return list, scanner.Err()
})

func (l *wordList) segment(text []rune) []string {
	best := make([]float64, len(text)+1)
	next := make([]int, len(text))
	for i := len(text) - 1; i >= 0; i-- {
		best[i] = math.Inf(-1)
		for end := i + 1; end <= min(len(text), i+l.maxRunes); end++ {
			entry, ok := l.entries[string(text[i:end])]
			if !ok && end > i+1 {
				continue
			}
			if score := math.Log(max(1, entry.count)/l.total) + best[end]; score > best[i] {
				best[i], next[i] = score, end
			}
		}
	}
	var words []string
	for i := 0; i < len(text); i = next[i] {
		words = append(words, string(text[i:next[i]]))
	}
	return words
}

func leadingHan(text string) []rune {
	var run []rune
	for _, r := range text {
		if !unicode.Is(unicode.Han, r) {
			break
		}
		run = append(run, r)
	}
	return run
}
