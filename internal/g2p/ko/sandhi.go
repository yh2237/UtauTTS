package ko

import "strings"

func join(a, b *syllable) {
	switch {
	case a.coda == 0:
	case b.onset == 'ㅇ':
		link(a, b)
	case b.onset == 'ㅎ':
		aspirate(a, b)
	case strings.ContainsRune("ㅎㄶㅀ", a.coda):
		weakenH(a, b)
	default:
		assimilate(a, b)
	}
}

func link(a, b *syllable) {
	if a.coda == 'ㅇ' {
		return
	}
	left, right := rune(0), a.coda
	if split, ok := linked[a.coda]; ok {
		left, right = split[0], split[1]
	}
	if b.vowel == 'ㅣ' || b.vowel == 'ㅕ' {
		switch right {
		case 'ㄷ':
			right = 'ㅈ'
		case 'ㅌ':
			right = 'ㅊ'
		}
	}
	a.coda, b.onset = left, right
}

func aspirate(a, b *syllable) {
	left, right := rune(0), rune(0)
	switch a.coda {
	case 'ㄱ', 'ㄲ', 'ㅋ', 'ㄳ':
		right = 'ㅋ'
	case 'ㄺ':
		left, right = 'ㄹ', 'ㅋ'
	case 'ㄷ', 'ㅅ', 'ㅆ', 'ㅊ', 'ㅌ':
		right = 'ㅌ'
		if (a.coda == 'ㄷ' || a.coda == 'ㅌ') && (b.vowel == 'ㅣ' || b.vowel == 'ㅕ') {
			right = 'ㅊ'
		}
	case 'ㄾ':
		left, right = 'ㄹ', 'ㅌ'
	case 'ㅈ':
		right = 'ㅊ'
	case 'ㄵ':
		left, right = 'ㄴ', 'ㅊ'
	case 'ㅂ', 'ㅍ', 'ㅄ', 'ㄿ':
		right = 'ㅍ'
	case 'ㄼ':
		left, right = 'ㄹ', 'ㅍ'
	case 'ㅎ':
		right = 'ㅎ'
	default:
		a.coda = closed[a.coda]
		return
	}
	a.coda, b.onset = left, right
}

func weakenH(a, b *syllable) {
	rest := map[rune]rune{'ㄶ': 'ㄴ', 'ㅀ': 'ㄹ'}[a.coda]
	switch {
	case aspirated[b.onset] != 0:
		a.coda, b.onset = rest, aspirated[b.onset]
	case b.onset == 'ㅅ':
		a.coda, b.onset = rest, 'ㅆ'
	case rest == 0:
		a.coda = 'ㄷ'
		assimilate(a, b)
	default:
		a.coda = rest
		assimilate(a, b)
	}
}

func assimilate(a, b *syllable) {
	tense := strings.ContainsRune("ㄵㄼㄾㄽㄿ", a.coda)
	a.coda = closed[a.coda]
	stop := nasals[a.coda] != 0
	switch {
	case (stop || tense) && tensed[b.onset] != 0:
		b.onset = tensed[b.onset]
	case b.onset == 'ㄹ' && a.coda == 'ㄴ':
		a.coda = 'ㄹ'
	case b.onset == 'ㄹ' && a.coda != 'ㄹ':
		b.onset = 'ㄴ'
		if stop {
			a.coda = nasals[a.coda]
		}
	case b.onset == 'ㄴ' && a.coda == 'ㄹ':
		b.onset = 'ㄹ'
	case stop && (b.onset == 'ㄴ' || b.onset == 'ㅁ'):
		a.coda = nasals[a.coda]
	}
}

func joinWords(a, b *syllable) {
	if a.coda = closed[a.coda]; a.coda != 0 && !strings.ContainsRune("ㅇㅎㄹ", b.onset) {
		assimilate(a, b)
	}
}

var plainVowels = pairs("ㅑㅏ ㅒㅐ ㅕㅓ ㅖㅔ ㅛㅗ ㅠㅜ")

func smoothVowel(s *syllable) {
	switch {
	case plainVowels[s.vowel] != 0 && strings.ContainsRune("ㅈㅉㅊ", s.onset):
		s.vowel = plainVowels[s.vowel]
	case s.vowel == 'ㅖ' && !strings.ContainsRune("ㅇㄹ", s.onset):
		s.vowel = 'ㅔ'
	case s.vowel == 'ㅢ' && s.onset != 'ㅇ':
		s.vowel = 'ㅣ'
	}
}
