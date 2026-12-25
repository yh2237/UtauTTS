package es

import "strings"

var esLetterNames = map[rune]string{
	'a': "a", 'b': "be", 'c': "ce", 'd': "de", 'e': "e", 'f': "efe", 'g': "ge", 'h': "hache", 'i': "i", 'j': "jota", 'k': "ka",
	'l': "ele", 'm': "eme", 'n': "ene", 'ñ': "eñe", 'o': "o", 'p': "pe", 'q': "cu", 'r': "erre", 's': "ese", 't': "te", 'u': "u",
	'v': "uve", 'w': "uve doble", 'x': "equis", 'y': "i griega", 'z': "zeta",
}

func spelledOut(word string, mixedCase bool) bool {
	lower := strings.ToLower(word)
	if strings.IndexFunc(lower, func(r rune) bool { return esLetterNames[r] == "" }) >= 0 {
		return false
	}
	if strings.IndexFunc(lower, esIsVowelLetter) < 0 {
		return lower != "y"
	}
	phones, err := esLetters(lower)
	if err != nil {
		return false
	}
	syllables := esSyllabify(phones)
	if len(syllables) == 0 {
		return true
	}
	if !mixedCase || len(word) < 2 || strings.ToUpper(word) != word {
		return false
	}
	first, last := syllables[0], syllables[len(syllables)-1]
	if len(first.onset) > 1 && !esOnsets[first.onset[0].symbol+first.onset[1].symbol] {
		return true
	}
	return len(last.coda) > 1 || strings.HasSuffix(lower, "h") || len(lower) == 2 && strings.Trim(lower, "aeiou") == ""
}

func spelledSyllables(word string) ([]esSyllable, error) {
	var names []string
	for _, r := range word {
		names = append(names, strings.Fields(esLetterNames[r])...)
	}
	var result []esSyllable
	for i, name := range names {
		syllables, err := spanishWord(name)
		if err != nil {
			return nil, err
		}
		for j := range syllables {
			if i+1 < len(names) && syllables[j].stress == 1 {
				syllables[j].stress = 2
			}
		}
		result = append(result, syllables...)
	}
	return result, nil
}
