package en

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

var (
	enSmall              = strings.Fields("zero one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen seventeen eighteen nineteen")
	enTens               = strings.Fields("zero ten twenty thirty forty fifty sixty seventy eighty ninety")
	numberPattern        = regexp.MustCompile(`[0-9]+(?:\.[0-9]+)?`)
	timePattern          = regexp.MustCompile(`\b([0-9]{1,2}):([0-9]{2})\b( [AaPp]\.[Mm])?`)
	groupedNumberPattern = regexp.MustCompile(`\b[0-9]{1,3}(?:,[0-9]{3})+\b`)
	ordinalPattern       = regexp.MustCompile(`(?i)\b([0-9]{1,3}(?:,[0-9]{3})+|[0-9]+)(?:st|nd|rd|th)\b`)
)

var enOrdinals = map[string]string{
	"one": "first", "two": "second", "three": "third", "five": "fifth", "eight": "eighth", "nine": "ninth", "twelve": "twelfth",
}

func EnglishCardinal(n uint64) string {
	if n < 20 {
		return enSmall[n]
	}
	if n < 100 {
		result := enTens[n/10]
		if n%10 != 0 {
			result += " " + enSmall[n%10]
		}
		return result
	}
	for _, group := range []struct {
		value uint64
		name  string
	}{{1000000000000, "trillion"}, {1000000000, "billion"}, {1000000, "million"}, {1000, "thousand"}, {100, "hundred"}} {
		if n >= group.value {
			result := EnglishCardinal(n/group.value) + " " + group.name
			if n%group.value != 0 {
				result += " " + EnglishCardinal(n%group.value)
			}
			return result
		}
	}
	return ""
}

func englishOrdinal(n uint64) string {
	words := EnglishCardinal(n)
	last := words[strings.LastIndexByte(words, ' ')+1:]
	head := strings.TrimSuffix(words, last)
	if ordinal := enOrdinals[last]; ordinal != "" {
		return head + ordinal
	}
	if stem, ok := strings.CutSuffix(last, "y"); ok {
		return head + stem + "ieth"
	}
	return words + "th"
}

// EnglishNumberは数字の並びを英語の語にする。小数点以下は1桁ずつ読む。
func EnglishNumber(s string) string {
	digitWord := func(digit rune) string {
		if digit < '0' || digit > '9' {
			return ""
		}
		return enSmall[digit-'0']
	}
	integer, fraction, decimal := strings.Cut(s, ".")
	n, err := strconv.ParseUint(integer, 10, 64)
	result := ""
	if err != nil || len(integer) > 15 || (len(integer) > 1 && integer[0] == '0') {
		for _, digit := range integer {
			result += " " + digitWord(digit)
		}
	} else {
		result = EnglishCardinal(n)
	}
	if decimal {
		result += " point"
		for _, digit := range fraction {
			result += " " + digitWord(digit)
		}
	}
	return strings.TrimSpace(result)
}

// Normalizeは英語の時刻・数字・割合を語へ広げる。
func Normalize(text string) string {
	text = norm.NFKC.String(text)
	text = ordinalPattern.ReplaceAllStringFunc(text, func(s string) string {
		n, err := strconv.ParseUint(strings.ReplaceAll(s[:len(s)-2], ",", ""), 10, 64)
		if err != nil || n >= 1e15 {
			return s
		}
		return englishOrdinal(n)
	})
	text = groupedNumberPattern.ReplaceAllStringFunc(text, func(s string) string { return strings.ReplaceAll(s, ",", "") })
	text = strings.NewReplacer("’", "'", "％", "%").Replace(text)
	text = expandAbbreviations(text)
	text = timePattern.ReplaceAllStringFunc(text, func(s string) string {
		parts := timePattern.FindStringSubmatch(s)
		hour, _ := strconv.Atoi(parts[1])
		minute, _ := strconv.Atoi(parts[2])
		suffix := parts[3]
		if hour > 23 || minute > 59 {
			return s
		}
		value := EnglishNumber(parts[1])
		if hour > 0 {
			value = EnglishCardinal(uint64(hour))
		}
		if minute == 0 && suffix == "" {
			return value + " o'clock"
		}
		if minute == 0 {
			return value + suffix
		}
		if minute < 10 {
			return value + " oh " + EnglishCardinal(uint64(minute)) + suffix
		}
		return value + " " + EnglishCardinal(uint64(minute)) + suffix
	})
	text = numberPattern.ReplaceAllStringFunc(text, func(s string) string { return " " + EnglishNumber(s) + " " })
	return strings.ReplaceAll(text, "%", " percent ")
}

// Wordsは英語の読みを作るときと同じ語の並びを返す。区切りは"<pause>"になる。
func Words(text string) []string {
	words, _ := latinWords(Normalize(text))
	return words
}

func latinWords(text string) ([]string, []rune) {
	var marks []rune
	var result []string
	var word strings.Builder
	flush := func() {
		if word.Len() > 0 {
			result = append(result, word.String())
			word.Reset()
		}
	}
	runes := []rune(text)
	letterAt := func(i int) bool { return i >= 0 && i < len(runes) && unicode.IsLetter(runes[i]) }
	for index, r := range runes {
		betweenLetters := r == '.' && letterAt(index-1) && !letterAt(index-2) && letterAt(index+1) && !letterAt(index+2)
		if unicode.IsLetter(r) || betweenLetters || r == '\'' && word.Len() > 0 && letterAt(index+1) {
			word.WriteRune(r)
			continue
		}
		flush()
		if !strings.ContainsRune(",.;:!?、。！？\n", r) || len(result) == 0 {
			continue
		}
		if result[len(result)-1] != "<pause>" {
			result = append(result, "<pause>")
			marks = append(marks, r)
		} else if r == '?' || strings.ContainsRune(",;:、", marks[len(marks)-1]) {
			marks[len(marks)-1] = r
		}
	}
	flush()
	return result, marks
}
