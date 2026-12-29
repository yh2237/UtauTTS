package g2p

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Abbreviations struct {
	Phrases   []PhraseAbbreviation
	Words     map[string]string
	Honorific func(name string) string
}

type PhraseAbbreviation struct {
	Pattern *regexp.Regexp
	Words   string
}

var abbreviationPattern = regexp.MustCompile(`\pL+\.`)

func (a Abbreviations) Expand(text string) string {
	for _, phrase := range a.Phrases {
		text = phrase.expand(text)
	}
	var b strings.Builder
	last := 0
	for _, at := range abbreviationPattern.FindAllStringIndex(text, -1) {
		before, _ := utf8.DecodeLastRuneInString(text[:at[0]])
		word, rest := text[at[0]:at[1]-1], text[at[1]:]
		if unicode.IsLetter(before) || unicode.IsDigit(before) {
			continue
		}
		words, known := a.Words[strings.ToLower(word)]
		initial := utf8.RuneCountInString(word) == 1 && strings.ToUpper(word) == word
		switch {
		case word == "D" && startsUpper(rest):
			words = a.Honorific(strings.FieldsFunc(rest, func(r rune) bool { return !unicode.IsLetter(r) })[0])
		case initial && strings.TrimSpace(rest) != "":
			words = word
		case !known:
			continue
		}
		b.WriteString(text[last:at[0]])
		b.WriteString(words)
		if known && endsSentence(rest) && (word == "etc" || strings.TrimSpace(rest) == "") {
			b.WriteByte('.')
		}
		last = at[1]
	}
	return b.String() + text[last:]
}

func (phrase PhraseAbbreviation) expand(text string) string {
	var b strings.Builder
	last := 0
	for _, at := range phrase.Pattern.FindAllStringSubmatchIndex(text, -1) {
		b.WriteString(text[last:at[0]])
		b.Write(phrase.Pattern.ExpandString(nil, phrase.Words, text, at))
		if text[at[1]-1] == '.' && endsSentence(text[at[1]:]) {
			b.WriteByte('.')
		}
		last = at[1]
	}
	return b.String() + text[last:]
}

func startsUpper(text string) bool {
	first, _ := utf8.DecodeRuneInString(strings.TrimLeft(text, " ¿¡«\"“"))
	return unicode.IsUpper(first)
}

func endsSentence(rest string) bool { return strings.TrimSpace(rest) == "" || startsUpper(rest) }
