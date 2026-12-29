package es

import (
	"regexp"

	"github.com/yh2237/UtauTTS/internal/g2p"
)

var abbreviations = g2p.Abbreviations{
	Phrases: esPhraseAbbreviations, Words: esAbbreviations,
	Honorific: func(string) string { return "don" },
}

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

var esPhraseAbbreviations = []g2p.PhraseAbbreviation{
	{Pattern: regexp.MustCompile(`EE\.? ?UU\.?`), Words: "Estados Unidos"},
	{Pattern: regexp.MustCompile(`(^|[^\pL])[pP]\. ?ej\.`), Words: "${1}por ejemplo"},
	{Pattern: regexp.MustCompile(`(^|[^\pL])a\. ?C\.`), Words: "${1}antes de Cristo"},
	{Pattern: regexp.MustCompile(`(^|[^\pL])d\. ?C\.`), Words: "${1}después de Cristo"},
	{Pattern: regexp.MustCompile(`([0-9]) ?[aA]\. ?[mM]\.`), Words: "${1} a eme"},
	{Pattern: regexp.MustCompile(`([0-9]) ?[pP]\. ?[mM]\.`), Words: "${1} pe eme"},
	{Pattern: regexp.MustCompile(`(^|[^\pL])[nN]\.? ?º`), Words: "${1}número"},
	{Pattern: regexp.MustCompile(`(^|[^\pL])M\.? ?ª`), Words: "${1}María"},
	{Pattern: regexp.MustCompile(`(^|[^\pL])D\.? ?ª`), Words: "${1}doña"},
}
