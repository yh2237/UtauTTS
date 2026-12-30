package en

import (
	"bytes"
	_ "embed"
	"strings"

	"github.com/yh2237/UtauTTS/internal/g2p"
)

type EnglishEntry struct {
	Phones string
	Source g2p.Source
}

//go:embed lexicon/cmudict.dict.gz
var cmuDictionary []byte

var cmuText = sortedText{gzipped: cmuDictionary, key: func(line []byte) []byte {
	word, _, _ := bytes.Cut(line, []byte{' '})
	word, _, _ = bytes.Cut(word, []byte{'('})
	return word
}}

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
	phones, err := lookupCMUDict(strings.ToLower(word))
	if err != nil || phones == "" {
		return EnglishEntry{}, err
	}
	return EnglishEntry{Phones: phones, Source: g2p.SourceCMU}, nil
}

func lookupEnglishDictionary(word string) (string, error) {
	entry, err := LookupEnglish(word)
	return entry.Phones, err
}

func lookupCMUDict(word string) (string, error) {
	text, err := cmuText.find(word)
	if err != nil || text == nil {
		return "", err
	}
	line, _, _ := bytes.Cut(text, []byte{'\n'})
	line, _, _ = bytes.Cut(line, []byte{'#'})
	fields := strings.Fields(string(line))
	if len(fields) < 2 || fields[0] != word {
		return "", nil
	}
	phones := strings.Join(fields[1:], " ")
	if skipCMUEntry(word, phones) {
		return "", nil
	}
	return phones, nil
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
