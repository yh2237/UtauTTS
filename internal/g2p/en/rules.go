package en

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

var englishInterjections = []struct {
	spelling *regexp.Regexp
	phones   string
}{
	{regexp.MustCompile(`^hm+$`), "HH AH0 M"},
	{regexp.MustCompile(`^m+h+m+$`), "AH0 M HH AH1 M"},
	{regexp.MustCompile(`^sh+$`), "SH"},
	{regexp.MustCompile(`^ps+t+$`), "P S T"},
	{regexp.MustCompile(`^pf+t+$`), "P F T"},
	{regexp.MustCompile(`^brr+$`), "B ER1"},
	{regexp.MustCompile(`^grr+$`), "G ER1"},
	{regexp.MustCompile(`^tsk$`), "T IH1 S K"},
}

func englishInterjectionPronunciation(word string) string {
	word = strings.ToLower(word)
	for _, interjection := range englishInterjections {
		if interjection.spelling.MatchString(word) {
			return interjection.phones
		}
	}
	return ""
}

// englishRepeatedLetterPronunciation handles lowercase repeated single letters (e.g., "aaa", "eee", "mmm")
// without falling into acronym expansions or OOV neural hallucinations.
func englishRepeatedLetterPronunciation(word string) (string, bool) {
	if !isRepeatedASCII(word) {
		return "", false
	}
	switch word[0] {
	case 'a':
		return "AA1", true
	case 'e', 'i':
		return "IY1", true
	case 'o', 'u':
		return "UW1", true
	case 'y':
		return "AY1", true
	case 'h':
		return "HH AA1", true
	case 'm':
		return "AH0 M", true
	case 'n':
		return "AH0 N", true
	case 'r':
		return "ER1", true
	case 'l':
		return "AH0 L", true
	case 'c':
		return "K AH0", true
	case 'q':
		return "K W AH0", true
	case 'x':
		return "K S AH0", true
	case 'w':
		return spellLetters(word), true
	default:
		consonant := map[byte]string{
			'b': "B", 'd': "D", 'f': "F", 'g': "G", 'j': "JH", 'k': "K",
			'p': "P", 's': "S", 't': "T", 'v': "V", 'z': "Z",
		}[word[0]]
		if consonant == "" {
			return "", false
		}
		return consonant + " AH0", true
	}
}

// 辞書・屈折で解決できない語だけを補う。強勢のない母音は不明のまま扱う。
func englishRulePronunciation(word string) (string, error) {
	word = strings.ToLower(strings.ReplaceAll(word, "’", "'"))
	if word == "" || strings.Trim(word, "abcdefghijklmnopqrstuvwxyz'") != "" || strings.Trim(word, "'") == "" {
		return "", fmt.Errorf("cannot infer English pronunciation for %q; specify an ARPAbet reading", word)
	}
	word = strings.ReplaceAll(word, "'", "")
	phones := englishSpellingPhones(word)
	if englishSpelledAcronyms[strings.ToUpper(word)] || !slices.ContainsFunc(phones, func(phone string) bool { return IsVowel(strings.ToLower(phone)) }) {
		return spellLetters(word), nil
	}
	return strings.Join(phones, " "), nil
}

type englishSpellingRule struct{ spelling, phones string }

// 長い綴りを先に照合する。
var englishSpellingGroups = []englishSpellingRule{
	{"eigh", "EY"}, {"igh", "AY"}, {"tion", "SH AH N"}, {"sion", "ZH AH N"},
	{"tch", "CH"}, {"dge", "JH"}, {"air", "EH R"},
	{"sh", "SH"}, {"ch", "CH"}, {"th", "TH"}, {"ph", "F"}, {"ng", "NG"},
	{"ck", "K"}, {"qu", "K W"}, {"wh", "W"},
	{"ee", "IY"}, {"ea", "IY"}, {"ai", "EY"}, {"ay", "EY"},
	{"oa", "OW"}, {"oo", "UW"}, {"ou", "AW"}, {"oi", "OY"}, {"oy", "OY"},
	{"au", "AO"}, {"aw", "AO"}, {"ie", "IY"}, {"ei", "EY"}, {"ew", "UW"},
	{"er", "ER"}, {"ir", "ER"}, {"ur", "ER"}, {"ar", "AA R"}, {"or", "AO R"},
}

func englishSpellingPhones(word string) []string {
	vowel := func(c byte) bool { return strings.ContainsRune("aeiouy", rune(c)) }
	var phones []string
	for i := 0; i < len(word); {
		rest := word[i:]
		if i == 0 && len(rest) > 1 {
			switch rest[:2] {
			case "kn", "gn", "pn", "wr", "ps":
				i++
				continue
			}
		}
		if rest == "mb" {
			phones = append(phones, "M")
			break
		}
		if rest == "le" && i > 0 && !vowel(word[i-1]) {
			phones = append(phones, "AH", "L")
			break
		}
		if rest == "e" && i > 1 && strings.ContainsAny(word[:i], "aeiouy") {
			break
		}
		if strings.HasPrefix(rest, "ow") {
			p := "AW"
			if len(rest) == 2 {
				p = "OW"
			}
			phones = append(phones, p)
			i += 2
			continue
		}
		matched := false
		for _, rule := range englishSpellingGroups {
			if strings.HasPrefix(rest, rule.spelling) {
				phones = append(phones, strings.Fields(rule.phones)...)
				i += len(rule.spelling)
				matched = true
				break
			}
		}
		if matched {
			continue
		}
		c := word[i]
		p := ""
		switch c {
		case 'a', 'e', 'i', 'o', 'u':
			p = map[byte]string{'a': "AE", 'e': "EH", 'i': "IH", 'o': "AA", 'u': "AH"}[c]
			// 語末の無音eは子音1つを挟んで直前の母音を長音化する。
			if len(rest) == 3 && rest[2] == 'e' && !vowel(rest[1]) && !strings.ContainsRune("rvw", rune(rest[1])) {
				p = map[byte]string{'a': "EY", 'e': "IY", 'i': "AY", 'o': "OW", 'u': "UW"}[c]
			}
		case 'c':
			p = "K"
			if len(rest) > 1 && strings.ContainsRune("eiy", rune(rest[1])) {
				p = "S"
			}
		case 'g':
			p = "G"
			if len(rest) > 1 && strings.ContainsRune("eiy", rune(rest[1])) {
				p = "JH"
			}
		case 'x':
			p = "K S"
			if i == 0 {
				p = "Z"
			}
		case 'y':
			p = "Y"
			if i > 0 {
				p = "IH"
				if len(rest) == 1 {
					p = "IY"
					if !strings.ContainsAny(word[:i], "aeiou") {
						p = "AY"
					}
				}
			}
		case 's':
			p = "S"
			if i > 0 && len(rest) > 1 && vowel(word[i-1]) && vowel(rest[1]) {
				p = "Z"
			}
		default:
			p = map[byte]string{'b': "B", 'd': "D", 'f': "F", 'h': "HH", 'j': "JH", 'k': "K", 'l': "L", 'm': "M", 'n': "N", 'p': "P", 'q': "K", 'r': "R", 't': "T", 'v': "V", 'w': "W", 'z': "Z"}[c]
		}
		phones = append(phones, strings.Fields(p)...)
		i++
		if !vowel(c) && i < len(word) && word[i] == c {
			i++
		}
	}
	return phones
}

// 生産的な接頭辞1つだけを既知の語幹や屈折に付ける。再帰的な除去はせず、任意の語を分割しない。
func englishPrefixedPronunciation(word string) (string, error) {
	word = strings.ToLower(word)
	for _, prefix := range []englishSpellingRule{
		{"micro", "M AY2 K R OW0"}, {"nano", "N AE2 N OW0"},
		{"hyper", "HH AY2 P ER0"}, {"cyber", "S AY2 B ER0"},
		{"non", "N AA2 N"}, {"pre", "P R IY0"},
		{"un", "AH0 N"}, {"re", "R IY0"},
	} {
		if !strings.HasPrefix(word, prefix.spelling) {
			continue
		}
		stem := strings.TrimPrefix(word, prefix.spelling)
		if len(stem) < 4 {
			continue
		}
		reading, err := lookupEnglishDictionary(stem)
		if err != nil {
			return "", err
		}
		if reading == "" {
			reading, err = englishInflectedPronunciation(stem)
		}
		if err != nil {
			return "", err
		}
		if reading != "" {
			return prefix.phones + " " + reading, nil
		}
	}
	return "", nil
}
