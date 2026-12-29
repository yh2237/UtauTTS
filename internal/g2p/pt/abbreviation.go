package pt

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/yh2237/UtauTTS/internal/g2p"
)

var abbreviations = g2p.Abbreviations{
	Phrases: ptPhraseAbbreviations, Words: ptAbbreviations,
	Honorific: func(name string) string {
		if strings.HasSuffix(name, "a") {
			return "dona"
		}
		return "dom"
	},
}

var ptAbbreviations = map[string]string{
	"sr": "senhor", "sra": "senhora", "srta": "senhorita", "srs": "senhores", "sras": "senhoras",
	"dr": "doutor", "dra": "doutora", "drs": "doutores", "dras": "doutoras", "prof": "professor", "profa": "professora", "profª": "professora",
	"eng": "engenheiro", "arq": "arquiteto", "gen": "general", "cel": "coronel", "sto": "santo", "sta": "santa",
	"pág": "página", "págs": "páginas", "cap": "capítulo", "art": "artigo", "fig": "figura", "vol": "volume",
	"núm": "número", "tel": "telefone", "av": "avenida", "aprox": "aproximadamente", "máx": "máximo", "mín": "mínimo",
	"etc": "etcétera", "jr": "júnior", "vs": "versus", "ltda": "limitada", "cia": "companhia", "obs": "observação",
}

var ptPhraseAbbreviations = []g2p.PhraseAbbreviation{
	{Pattern: regexp.MustCompile(`(^|[^\pL])[pP]\. ?ex\.`), Words: "${1}por exemplo"},
	{Pattern: regexp.MustCompile(`(^|[^\pL])a\. ?C\.`), Words: "${1}antes de Cristo"},
	{Pattern: regexp.MustCompile(`(^|[^\pL])d\. ?C\.`), Words: "${1}depois de Cristo"},
	{Pattern: regexp.MustCompile(`(^|[^\pL])[nN]\.? ?[º°]`), Words: "${1}número"},
	{Pattern: regexp.MustCompile(`(^|[^\pL])M\.? ?ª`), Words: "${1}Maria"},
	{Pattern: regexp.MustCompile(`(^|[^\pL])D\.? ?ª`), Words: "${1}dona"},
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

func expandAbbreviations(text string) string {
	text = ptCenturyPattern.ReplaceAllStringFunc(text, func(match string) string {
		parts := ptCenturyPattern.FindStringSubmatch(match)
		return parts[1] + "éculo " + strconv.Itoa(ptRomanNumber(parts[2]))
	})
	return abbreviations.Expand(text)
}
