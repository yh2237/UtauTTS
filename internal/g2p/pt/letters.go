package pt

import (
	"regexp"
	"strings"
)

var ptAcronymCluster = regexp.MustCompile(`[bcdfgjkpqtv][^aeiouylrh]`)

var ptLetterNames = map[rune]string{
	'a': "á", 'b': "bê", 'c': "cê", 'd': "dê", 'e': "ê", 'f': "éfe", 'g': "gê", 'h': "agá", 'i': "i", 'j': "jóta", 'k': "cá",
	'l': "éle", 'm': "ême", 'n': "êne", 'o': "ó", 'p': "pê", 'q': "quê", 'r': "érre", 's': "ésse", 't': "tê", 'u': "u",
	'v': "vê", 'w': "dáblio", 'x': "xis", 'y': "ípsilon", 'z': "zê",
}

func spelledOut(word string, mixedCase bool) bool {
	lower := strings.ToLower(word)
	if strings.IndexFunc(lower, func(r rune) bool { return ptLetterNames[r] == "" }) >= 0 {
		return false
	}
	if strings.IndexFunc(lower, func(r rune) bool { return ptIsVowelLetter(r) || r == 'y' }) < 0 {
		return true
	}
	if !mixedCase || len(word) < 2 || strings.ToUpper(word) != word {
		return false
	}
	if strings.Trim(lower, "aeiou") == "" {
		return true
	}
	first, last := strings.IndexAny(lower, "aeiouy"), strings.LastIndexAny(lower, "aeiouy")
	if first > 2 || first == 2 && !ptOnsets[strings.NewReplacer("c", "k", "g", "ɡ").Replace(lower[:2])] && lower[:2] != "ch" {
		return true
	}
	return len(lower)-last > 2 || strings.ContainsAny(lower[last+1:], "bcdfghjkpqtv") || ptAcronymCluster.MatchString(lower)
}

func spelledSyllables(word string) ([]ptSyllable, error) {
	var result []ptSyllable
	letters := []rune(word)
	for i, r := range letters {
		syllables, err := portugueseWord(ptLetterNames[r])
		if err != nil {
			return nil, err
		}
		for j := range syllables {
			if i+1 < len(letters) && syllables[j].stress == 1 {
				syllables[j].stress, syllables[j].demoted = 2, true
			}
		}
		result = append(result, syllables...)
	}
	return result, nil
}
