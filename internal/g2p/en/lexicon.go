package en

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"fmt"
	"strings"
	"sync"

	"github.com/yh2237/UtauTTS/internal/g2p"
)

type EnglishEntry struct {
	Phones string
	Source g2p.Source
}

//go:embed lexicon/cmudict.dict.gz
var cmuDictionary []byte

var (
	englishLexiconOnce sync.Once
	cmuWords           map[string]string
	cmuError           error
)

// Non-word abbreviation expansions in CMUdict that misread lowercase or ordinary inputs.
var cmuExcludedWords = map[string]bool{
	"aaa":  true,
	"abcs": true,
	"acc":  true,
	"aug":  true,
	"blvd": true,
	"cds":  true,
	"cgi":  true,
	"cmx":  true,
	"cnet": true,
	"dvds": true,
}

// LookupEnglishはMisaki Gold辞書を先に引き、無い語だけノイズを除外したCMUdictを引く。
func LookupEnglish(word string) (EnglishEntry, error) {
	if phones, err := lookupMisakiGold(word); err == nil && phones != "" {
		return EnglishEntry{Phones: phones, Source: g2p.SourceMisaki}, nil
	}
	englishLexiconOnce.Do(func() {
		cmuWords, cmuError = loadCMUDict(cmuDictionary)
		if cmuError == nil && len(cmuWords) < 100000 {
			cmuError = fmt.Errorf("incomplete embedded English dictionary")
		}
	})
	if cmuError != nil {
		return EnglishEntry{}, cmuError
	}
	key := strings.ToLower(word)
	if phones := cmuWords[key]; phones != "" {
		return EnglishEntry{Phones: phones, Source: g2p.SourceCMU}, nil
	}
	return EnglishEntry{}, nil
}

func lookupEnglishDictionary(word string) (string, error) {
	entry, err := LookupEnglish(word)
	return entry.Phones, err
}

func loadCMUDict(data []byte) (map[string]string, error) {
	reader, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	words := make(map[string]string, 130000)
	scanner := bufio.NewScanner(reader)
	for scanner.Scan() {
		line := scanner.Text()
		// CMUdictは「語 音素...」の空白区切りで、#以降は注釈。
		line, _, _ = strings.Cut(line, "#")
		fields := strings.Fields(line)
		if len(fields) < 2 || strings.Contains(fields[0], "(") {
			continue
		}
		word := strings.ToLower(fields[0])
		phones := strings.Join(fields[1:], " ")
		if skipCMUEntry(word, phones) {
			continue
		}
		words[word] = phones
	}
	return words, scanner.Err()
}

func skipCMUEntry(word, phones string) bool {
	if cmuExcludedWords[word] {
		return true
	}
	if isRepeatedASCII(word) {
		return true
	}
	return isCMUSpelledAcronym(word, phones)
}

func isRepeatedASCII(word string) bool {
	if len(word) < 2 {
		return false
	}
	first := word[0]
	if first < 'a' || first > 'z' {
		return false
	}
	for i := 1; i < len(word); i++ {
		if word[i] != first {
			return false
		}
	}
	return true
}

func isCMUSpelledAcronym(word, phones string) bool {
	if len(word) < 2 {
		return false
	}
	var expected strings.Builder
	for i := 0; i < len(word); i++ {
		c := word[i]
		if c < 'a' || c > 'z' {
			return false
		}
		name, ok := englishLetterNames[rune(c-'a'+'A')]
		if !ok {
			return false
		}
		if i > 0 {
			expected.WriteByte(' ')
		}
		expected.WriteString(stripARPAbetStress(name))
	}
	return stripARPAbetStress(phones) == expected.String()
}

func stripARPAbetStress(phones string) string {
	var b strings.Builder
	b.Grow(len(phones))
	for i := 0; i < len(phones); i++ {
		if phones[i] < '0' || phones[i] > '9' {
			b.WriteByte(phones[i])
		}
	}
	return b.String()
}
