package pt

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

var ptAbbreviations = map[string]string{
	"sr": "senhor", "sra": "senhora", "srta": "senhorita", "srs": "senhores", "sras": "senhoras",
	"dr": "doutor", "dra": "doutora", "drs": "doutores", "dras": "doutoras", "prof": "professor", "profa": "professora", "profª": "professora",
	"eng": "engenheiro", "arq": "arquiteto", "gen": "general", "cel": "coronel", "sto": "santo", "sta": "santa",
	"pág": "página", "págs": "páginas", "cap": "capítulo", "art": "artigo", "fig": "figura", "vol": "volume",
	"núm": "número", "tel": "telefone", "av": "avenida", "aprox": "aproximadamente", "máx": "máximo", "mín": "mínimo",
	"etc": "etcétera", "jr": "júnior", "vs": "versus", "ltda": "limitada", "cia": "companhia", "obs": "observação",
}

var ptPhraseAbbreviations = []struct {
	pattern *regexp.Regexp
	words   string
}{
	{regexp.MustCompile(`(^|[^\pL])[pP]\. ?ex\.`), "${1}por exemplo"},
	{regexp.MustCompile(`(^|[^\pL])a\. ?C\.`), "${1}antes de Cristo"},
	{regexp.MustCompile(`(^|[^\pL])d\. ?C\.`), "${1}depois de Cristo"},
	{regexp.MustCompile(`(^|[^\pL])[nN]\.? ?[º°]`), "${1}número"},
}

var (
	ptCenturyPattern = regexp.MustCompile(`\b([Ss])(?:éculo|éc\.) ([XVI]+)\b`)
	ptRomanDigits    = map[rune]int{'I': 1, 'V': 5, 'X': 10}
)

func ptRomanNumber(roman string) int {
	total, previous := 0, 0
	for _, r := range roman {
		value := ptRomanDigits[r]
		if value > previous {
			total -= 2 * previous
		}
		total, previous = total+value, value
	}
	return total
}

var ptAbbreviationPattern = regexp.MustCompile(`[\pLª]+\.`)

func expandAbbreviations(text string) string {
	text = ptCenturyPattern.ReplaceAllStringFunc(text, func(match string) string {
		parts := ptCenturyPattern.FindStringSubmatch(match)
		return parts[1] + "éculo " + strconv.Itoa(ptRomanNumber(parts[2]))
	})
	for _, phrase := range ptPhraseAbbreviations {
		var b strings.Builder
		last := 0
		for _, at := range phrase.pattern.FindAllStringSubmatchIndex(text, -1) {
			b.WriteString(text[last:at[0]])
			b.Write(phrase.pattern.ExpandString(nil, phrase.words, text, at))
			if text[at[1]-1] == '.' && endsSentence(text[at[1]:]) {
				b.WriteByte('.')
			}
			last = at[1]
		}
		text = b.String() + text[last:]
	}
	var b strings.Builder
	last := 0
	for _, at := range ptAbbreviationPattern.FindAllStringIndex(text, -1) {
		before, _ := utf8.DecodeLastRuneInString(text[:at[0]])
		word, rest := text[at[0]:at[1]-1], text[at[1]:]
		if unicode.IsLetter(before) || unicode.IsDigit(before) {
			continue
		}
		words, known := ptAbbreviations[strings.ToLower(word)]
		single := utf8.RuneCountInString(word) == 1 && strings.ToUpper(word) == word
		switch {
		case word == "D" && startsUpper(rest):
			words = "dom"
			if name := strings.FieldsFunc(rest, func(r rune) bool { return !unicode.IsLetter(r) }); strings.HasSuffix(name[0], "a") {
				words = "dona"
			}
		case single && strings.TrimSpace(rest) != "":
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

func startsUpper(rest string) bool {
	first, _ := utf8.DecodeRuneInString(strings.TrimLeft(rest, " «\"“"))
	return unicode.IsUpper(first)
}

func endsSentence(rest string) bool { return strings.TrimSpace(rest) == "" || startsUpper(rest) }
