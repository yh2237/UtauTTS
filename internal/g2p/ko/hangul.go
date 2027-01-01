package ko

import "strings"

const (
	onsetLetters = "ㄱㄲㄴㄷㄸㄹㅁㅂㅃㅅㅆㅇㅈㅉㅊㅋㅌㅍㅎ"
	vowelLetters = "ㅏㅐㅑㅒㅓㅔㅕㅖㅗㅘㅙㅚㅛㅜㅝㅞㅟㅠㅡㅢㅣ"
	codaLetters  = "ㄱㄲㄳㄴㄵㄶㄷㄹㄺㄻㄼㄽㄾㄿㅀㅁㅂㅄㅅㅆㅇㅈㅊㅋㅌㅍㅎ"

	firstSyllable = '가'
	lastSyllable  = '힣'
)

var onsetRunes, vowelRunes, codaRunes = []rune(onsetLetters), []rune(vowelLetters), []rune(codaLetters)

type syllable struct {
	onset, vowel, coda rune
	fixed              bool
}

func isHangul(r rune) bool { return r >= firstSyllable && r <= lastSyllable }

func decompose(r rune) syllable {
	index := int(r - firstSyllable)
	s := syllable{onset: onsetRunes[index/588], vowel: vowelRunes[index%588/28]}
	if coda := index % 28; coda > 0 {
		s.coda = codaRunes[coda-1]
	}
	return s
}

func (s syllable) compose() rune {
	coda := 0
	if s.coda != 0 {
		coda = letterIndex(codaRunes, s.coda) + 1
	}
	return firstSyllable + rune(letterIndex(onsetRunes, s.onset)*588+letterIndex(vowelRunes, s.vowel)*28+coda)
}

func letterIndex(letters []rune, letter rune) int {
	for i, r := range letters {
		if r == letter {
			return i
		}
	}
	return 0
}

func decomposeAll(word string) []syllable {
	var result []syllable
	for _, r := range word {
		if isHangul(r) {
			result = append(result, decompose(r))
		}
	}
	return result
}

func composeAll(syllables []syllable) string {
	var b strings.Builder
	for _, s := range syllables {
		b.WriteRune(s.compose())
	}
	return b.String()
}

func pairs(text string) map[rune]rune {
	result := map[rune]rune{}
	runes := []rune(strings.ReplaceAll(text, " ", ""))
	for i := 0; i+1 < len(runes); i += 2 {
		result[runes[i]] = runes[i+1]
	}
	return result
}

var (
	tensed    = pairs("ㄱㄲ ㄷㄸ ㅂㅃ ㅅㅆ ㅈㅉ")
	aspirated = pairs("ㄱㅋ ㄷㅌ ㅂㅍ ㅈㅊ")
	closed    = pairs("ㄱㄱ ㄲㄱ ㄳㄱ ㅋㄱ ㄺㄱ ㄴㄴ ㄵㄴ ㄶㄴ ㄷㄷ ㅅㄷ ㅆㄷ ㅈㄷ ㅊㄷ ㅌㄷ ㅎㄷ ㄹㄹ ㄼㄹ ㄽㄹ ㄾㄹ ㅀㄹ ㅁㅁ ㄻㅁ ㅂㅂ ㅍㅂ ㅄㅂ ㄿㅂ ㅇㅇ")
	nasals    = pairs("ㄱㅇ ㄷㄴ ㅂㅁ")
)

var linked = map[rune][2]rune{
	'ㄳ': {'ㄱ', 'ㅆ'}, 'ㄵ': {'ㄴ', 'ㅈ'}, 'ㄶ': {0, 'ㄴ'}, 'ㄺ': {'ㄹ', 'ㄱ'}, 'ㄻ': {'ㄹ', 'ㅁ'}, 'ㄼ': {'ㄹ', 'ㅂ'}, 'ㄽ': {'ㄹ', 'ㅆ'},
	'ㄾ': {'ㄹ', 'ㅌ'}, 'ㄿ': {'ㄹ', 'ㅍ'}, 'ㅀ': {0, 'ㄹ'}, 'ㅄ': {'ㅂ', 'ㅆ'}, 'ㅎ': {0, 'ㅇ'},
}
