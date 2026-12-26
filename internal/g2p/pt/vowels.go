package pt

import (
	_ "embed"
	"strings"
	"sync"
)

//go:embed mid_vowels.txt
var ptMidVowelText string

var ptMidVowels = sync.OnceValue(func() map[string]bool {
	table := map[string]bool{}
	for line := range strings.Lines(ptMidVowelText) {
		if ending, height, ok := strings.Cut(strings.TrimSpace(line), " "); ok {
			table[ending] = height == "open"
		}
	}
	return table
})

func ptMarkMidVowels(word string, syllables []ptSyllable) {
	for i, syllable := range syllables {
		head := &syllable.nucleus[0]
		if syllable.stress != 1 || head.symbol != "e" && head.symbol != "o" || head.accent != 0 || head.nasal || head.nucleus != "" {
			continue
		}
		head.open = !ptBeforeVowelOrNasal(syllable, i, syllables) && ptOpenVowel([]rune("^"+ptSpelling(word)), head.at+1)
	}
}

func ptOpenVowel(word []rune, vowel int) bool {
	for start := 0; start <= vowel; start++ {
		if open, ok := ptMidVowels()[string(word[start:])]; ok {
			return open
		}
	}
	return false
}
