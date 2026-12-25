package es

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var esAbbreviations = map[string]string{
	"sr": "señor", "sra": "señora", "srta": "señorita", "sres": "señores", "sras": "señoras",
	"dr": "doctor", "dra": "doctora", "dres": "doctores", "prof": "profesor", "profa": "profesora",
	"lic": "licenciado", "ing": "ingeniero", "arq": "arquitecto", "gral": "general", "cnel": "coronel",
	"sto": "santo", "sta": "santa", "fr": "fray", "mons": "monseñor", "dña": "doña",
	"ud": "usted", "uds": "ustedes", "vd": "usted", "vds": "ustedes",
	"pág": "página", "págs": "páginas", "cap": "capítulo", "art": "artículo", "fig": "figura", "vol": "volumen",
	"núm": "número", "núms": "números", "tel": "teléfono", "av": "avenida", "avda": "avenida", "dpto": "departamento", "depto": "departamento",
	"aprox": "aproximadamente", "máx": "máximo", "mín": "mínimo", "etc": "etcétera", "jr": "júnior", "vs": "versus",
}

var esPhraseAbbreviations = []struct {
	pattern *regexp.Regexp
	words   string
}{
	{regexp.MustCompile(`EE\.? ?UU\.?`), "Estados Unidos"},
	{regexp.MustCompile(`(^|[^\pL])[pP]\. ?ej\.`), "${1}por ejemplo"},
	{regexp.MustCompile(`(^|[^\pL])a\. ?C\.`), "${1}antes de Cristo"},
	{regexp.MustCompile(`(^|[^\pL])d\. ?C\.`), "${1}después de Cristo"},
	{regexp.MustCompile(`([0-9]) ?[aA]\. ?[mM]\.`), "${1} a eme"},
	{regexp.MustCompile(`([0-9]) ?[pP]\. ?[mM]\.`), "${1} pe eme"},
	{regexp.MustCompile(`(^|[^\pL])[nN]\.? ?º`), "${1}número"},
}

var esAbbreviationPattern = regexp.MustCompile(`\pL+\.`)

func expandAbbreviations(text string) string {
	for _, phrase := range esPhraseAbbreviations {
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
	for _, at := range esAbbreviationPattern.FindAllStringIndex(text, -1) {
		before, _ := utf8.DecodeLastRuneInString(text[:at[0]])
		word, rest := text[at[0]:at[1]-1], text[at[1]:]
		if unicode.IsLetter(before) || unicode.IsDigit(before) {
			continue
		}
		words, known := esAbbreviations[strings.ToLower(word)]
		single := utf8.RuneCountInString(word) == 1 && strings.ToUpper(word) == word
		switch {
		case word == "D" && startsUpper(rest):
			words = "don"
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
	first, _ := utf8.DecodeRuneInString(strings.TrimLeft(rest, " ¿¡«\"“"))
	return unicode.IsUpper(first)
}

func endsSentence(rest string) bool { return strings.TrimSpace(rest) == "" || startsUpper(rest) }
