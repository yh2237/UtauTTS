package ko

import (
	_ "embed"
	"regexp"
	"strings"
	"sync"

	"github.com/yh2237/UtauTTS/internal/g2p"
	"github.com/yh2237/UtauTTS/internal/g2p/en"
	"github.com/yh2237/UtauTTS/internal/linguistics"
)

//go:embed loanwords.txt
var loanwordsText string

var loanwords = sync.OnceValue(func() map[string]string { return tableEntries(loanwordsText) })

var (
	latinPattern  = regexp.MustCompile(`[A-Za-z]+(?:['’][A-Za-z]+)?`)
	joinedLatin   = regexp.MustCompile(`(?i)\b(?:wi-fi|k-pop|e-mail|u-tau|mp3|mp4|3d|2d)\b`)
	letterNames   = strings.Fields("에이 비 씨 디 이 에프 지 에이치 아이 제이 케이 엘 엠 엔 오 피 큐 알 에스 티 유 브이 더블유 엑스 와이 제트")
	vowelGroups   = regexp.MustCompile(`[aeiou]+|y`)
	englishVowels = map[string]string{
		"aa": "ㅏ", "ae": "ㅐ", "ah": "ㅓ", "ax": "ㅓ", "ao": "ㅗ", "aw": "ㅏㅜ", "ay": "ㅏㅣ", "eh": "ㅔ", "er": "ㅓ", "ey": "ㅔㅣ",
		"ih": "ㅣ", "iy": "ㅣ", "ow": "ㅗ", "oy": "ㅗㅣ", "uh": "ㅜ", "uw": "ㅜ",
	}
	englishOnsets = map[string]rune{
		"b": 'ㅂ', "ch": 'ㅊ', "d": 'ㄷ', "dh": 'ㄷ', "f": 'ㅍ', "g": 'ㄱ', "hh": 'ㅎ', "jh": 'ㅈ', "k": 'ㅋ', "l": 'ㄹ', "m": 'ㅁ', "n": 'ㄴ',
		"p": 'ㅍ', "r": 'ㄹ', "s": 'ㅅ', "sh": 'ㅅ', "t": 'ㅌ', "th": 'ㅅ', "v": 'ㅂ', "z": 'ㅈ', "zh": 'ㅈ', "w": 'ㅇ', "y": 'ㅇ', "ts": 'ㅊ', "dz": 'ㅈ',
	}
	englishCodas = map[string]rune{"m": 'ㅁ', "n": 'ㄴ', "ng": 'ㅇ', "l": 'ㄹ', "k": 'ㄱ', "p": 'ㅂ', "t": 'ㅅ'}
	shortVowels  = words("aa ae ah eh ih uh ao")
	wVowels      = map[rune]rune{'ㅏ': 'ㅘ', 'ㅐ': 'ㅙ', 'ㅓ': 'ㅝ', 'ㅔ': 'ㅞ', 'ㅗ': 'ㅝ', 'ㅣ': 'ㅟ', 'ㅜ': 'ㅜ'}
	yVowels      = map[rune]rune{'ㅏ': 'ㅑ', 'ㅐ': 'ㅒ', 'ㅓ': 'ㅕ', 'ㅔ': 'ㅖ', 'ㅗ': 'ㅛ', 'ㅣ': 'ㅣ', 'ㅜ': 'ㅠ'}
)

func readLatin(text string) string {
	return latinPattern.ReplaceAllStringFunc(text, foreignWord)
}

func readJoinedLatin(word string) string { return foreignWord(strings.ReplaceAll(word, "-", "")) }

func foreignWord(word string) string {
	if reading, ok := g2p.ForeignReading(linguistics.LanguageKorean, word); ok {
		return reading
	}
	lower := strings.ToLower(word)
	if len(word) == 1 || !vowelGroups.MatchString(lower) {
		return spellLetters(word)
	}
	if reading := loanwords()[lower]; reading != "" && (word != strings.ToUpper(word) || len(word) > 4) {
		return reading
	}
	if word == strings.ToUpper(word) {
		if _, err := en.LookupEnglish(word); err != nil || len(word) < 5 {
			return spellLetters(word)
		}
	}
	reading, err := en.ResolveInContext(word, "", "")
	if err != nil || reading.Phones == "" {
		return spellLetters(word)
	}
	return composeAll(transcribe(word, en.NormalizePhones(strings.Fields(reading.Phones))))
}

func spellLetters(word string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(word) {
		if r >= 'a' && r <= 'z' {
			b.WriteString(letterNames[r-'a'])
		}
	}
	return b.String()
}

func transcribe(word string, phones []string) []syllable {
	named := isLatin(rune(word[0])) && word[0] <= 'Z' && strings.HasSuffix(word, "s")
	word = strings.ToLower(word)
	phones = joinAffricates(phones)
	spelled := vowelGroups.FindAllString(word, -1)
	var s []syllable
	vowel := 0
	last := func() *syllable {
		if len(s) == 0 || s[len(s)-1].coda != 0 {
			return nil
		}
		return &s[len(s)-1]
	}
	for i := 0; i < len(phones); i++ {
		phone := phones[i]
		if en.IsVowel(phone) {
			letters := ""
			if vowel < len(spelled) {
				letters = spelled[vowel]
			}
			vowel++
			s = append(s, vowelSyllables(phones, i, letters, word)...)
			continue
		}
		next := phoneAt(phones, i+1)
		onset := en.IsVowel(next) || (next == "w" || next == "y" && strings.HasPrefix(phoneAt(phones, i+2), "u")) && en.IsVowel(phoneAt(phones, i+2)) && phone != "l" && phone != "r"
		if onset && phone != "ng" {
			if phone == "l" && i > 0 && phoneAt(phones, i-1) != "m" && phoneAt(phones, i-1) != "n" && phoneAt(phones, i-1) != "ng" {
				if before := last(); before != nil {
					before.coda = 'ㄹ'
				}
			}
			continue
		}
		coda := englishCodas[phone]
		if strings.Contains("k p t", phone) && (!shortVowels[phoneAt(phones, i-1)] || strings.Contains("l r m n", next) && next != "") {
			coda = 0
		}
		switch before := last(); {
		case next == "y" && englishOnsets[phone] != 0:
			s = append(s, syllable{onset: englishOnsets[phone], vowel: 'ㅣ'})
		case phone == "r" || phone == "w" || phone == "y" || phone == "hh":
		case coda != 0 && before != nil:
			before.coda = coda
			if phone == "l" && (next == "m" || next == "n") {
				s = append(s, syllable{onset: 'ㄹ', vowel: 'ㅡ'})
			}
		case phone == "z" && next == "" && named:
			s = append(s, syllable{onset: 'ㅅ', vowel: 'ㅡ'})
		case phone == "sh" && next == "":
			s = append(s, syllable{onset: 'ㅅ', vowel: 'ㅣ'})
		case phone == "sh":
			s = append(s, syllable{onset: 'ㅅ', vowel: 'ㅠ'})
		case phone == "ch" || phone == "jh" || phone == "zh":
			s = append(s, syllable{onset: englishOnsets[phone], vowel: 'ㅣ'})
		case englishOnsets[phone] != 0:
			s = append(s, syllable{onset: englishOnsets[phone], vowel: 'ㅡ'})
			if phone == "l" {
				s[len(s)-1] = syllable{onset: 'ㅇ', vowel: 'ㅡ', coda: 'ㄹ'}
			}
		}
	}
	return s
}

func vowelSyllables(phones []string, i int, letters, word string) []syllable {
	phone, previous, next, afterNext := phones[i], phoneAt(phones, i-1), phoneAt(phones, i+1), phoneAt(phones, i+2)
	vowels := []rune(englishVowels[phone])
	final := func(consonant string) bool { return next == consonant && afterNext == "" }
	switch phone {
	case "aa":
		if strings.HasPrefix(letters, "o") && next != "r" || letters == "a" && previous == "w" {
			vowels[0] = 'ㅗ'
		}
	case "ah", "ih":
		switch {
		case letters == "e" && i <= 2 && !en.IsVowel(next) && en.IsVowel(afterNext) && startsWithAny(word, []string{"de", "re", "be", "pre"}):
			vowels[0] = 'ㅣ'
		case phone == "ih" && next == "r" && !en.IsVowel(afterNext):
			vowels = append(vowels, 'ㅓ')
		case phone == "ih":
		case final("l") && strings.HasSuffix(word, "le"), final("n") && letters == "e", final("n") && letters == "o" && (previous == "s" || previous == "z"):
			vowels[0] = 'ㅡ'
		case letters == "a" && next != "l" && next != "n":
			vowels[0] = 'ㅏ'
		case letters == "i":
			vowels[0] = 'ㅣ'
		case letters == "e" && next != "n":
			vowels[0] = 'ㅔ'
		}
	case "eh":
		if next == "r" && !en.IsVowel(afterNext) {
			vowels = []rune("ㅔㅓ")
		}
	case "iy", "uh":
		if next == "r" && !en.IsVowel(afterNext) {
			vowels = append(vowels, 'ㅓ')
		}
	case "aw":
		if next == "er" {
			vowels = vowels[:1]
		}
	case "er":
		if previous == "aw" {
			vowels[0] = 'ㅝ'
		}
	case "uw":
		if strings.Contains("t d n", previous) && previous != "" && startsWithAny(letters, []string{"e", "u"}) {
			vowels[0] = 'ㅠ'
		}
	}
	first := syllable{onset: 'ㅇ', vowel: vowels[0]}
	var result []syllable
	switch previous {
	case "", "ng":
	case "w", "y":
		glides := yVowels
		if previous == "w" {
			glides = wVowels
		}
		onset := englishOnsets[phoneAt(phones, i-2)]
		if onset != 0 && previous == "y" && phone != "uw" && phone != "uh" {
			break
		}
		first.vowel = glides[first.vowel]
		switch {
		case onset == 0 || onset == 'ㄹ':
		case previous == "w" && !strings.ContainsRune("ㅋㄱㅎ", onset):
			result = append(result, syllable{onset: onset, vowel: 'ㅡ'})
		default:
			first.onset = onset
		}
	case "sh":
		first.onset, first.vowel = 'ㅅ', yVowels[first.vowel]
	case "er":
		first.onset = 'ㄹ'
	default:
		if onset := englishOnsets[previous]; onset != 0 {
			first.onset = onset
		}
	}
	result = append(result, first)
	if len(vowels) > 1 {
		result = append(result, syllable{onset: 'ㅇ', vowel: vowels[1]})
	}
	return result
}

func phoneAt(phones []string, i int) string {
	if i < 0 || i >= len(phones) {
		return ""
	}
	return phones[i]
}

func joinAffricates(phones []string) []string {
	var result []string
	for i := 0; i < len(phones); i++ {
		if i+1 < len(phones) && (phones[i] == "t" && phones[i+1] == "s" || phones[i] == "d" && phones[i+1] == "z") {
			result = append(result, phones[i]+phones[i+1])
			i++
			continue
		}
		result = append(result, phones[i])
	}
	return result
}
