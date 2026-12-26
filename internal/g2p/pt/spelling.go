package pt

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

var (
	ptVoicedXPattern = regexp.MustCompile(`^(in|co|pre|re|des)?h?([eê])x([aeiouáéíóúâêô])`)
	ptSilentXPattern = regexp.MustCompile(`x(c[eiéêí]|s)`)
	ptTransPattern   = regexp.MustCompile(`^tr([aâ])ns([aeiouáéíóúâêô])`)
	ptDoubledLetters = strings.NewReplacer("chr", "cr", "obsequi", "obzequi", "obséqui", "obzéqui", "ph", "f", "th", "t", "ck", "k", "ll", "l", "nn", "n", "mm", "m", "tt", "t", "pp", "p", "ff", "f", "bb", "b", "dd", "d", "gg", "g", "zz", "z", "sç", "ç")
	ptSStems         = []string{"próxim", "proxim", "máxim", "maxim", "auxíli", "auxili", "troux", "sintax"}
	ptKsStems        = []string{
		"táxi", "taxi", "taxon", "tóxi", "toxi", "sexo", "sexu", "sexa", "sexy", "fix", "nexo", "nexa", "nexã", "nexõ", "plex", "flex", "flux", "dox", "convex",
		"lexi", "léxi", "laxia", "láxia", "raxia", "taxia", "axil", "axio", "oxid", "óxid", "oxig", "oxít", "boxe", "boxi", "maxil", "saxo", "saxã", "marx", "nóxi", "texas",
	}
	ptSoundedUStems = []string{
		"frequen", "frequên", "sequen", "sequên", "eloque", "eloquê", "tranquil", "cinquent", "quinque", "quinquê", "delinque", "delinqui", "obliqui",
		"exequí", "exequi", "ubiqui", "iniqui", "aquedu", "aquífer", "aguent", "unguent", "linguíst", "linguist", "língue", "pinguim", "pinguin", "sagui",
		"sanguíneo", "ambiguid", "contiguid", "exiguid", "argui", "enxágue", "enxague", "deságue", "averigue", "apazigue",
	}
	ptEquStems = []string{"equest", "equid", "equin", "equilát", "equilat"}
)

func ptSpelling(word string) string {
	word = ptDoubledLetters.Replace(word)
	word = ptVoicedXPattern.ReplaceAllString(word, "${1}${2}z${3}")
	word = ptSilentXPattern.ReplaceAllString(word, "$1")
	word = ptTransPattern.ReplaceAllString(word, "tr${1}nz$2")
	for _, stem := range ptSStems {
		word = strings.ReplaceAll(word, stem, strings.Replace(stem, "x", "ss", 1))
	}
	for _, stem := range ptKsStems {
		word = strings.ReplaceAll(word, stem, strings.Replace(stem, "x", "cs", 1))
	}
	sounded := strings.NewReplacer("qu", "qü", "gu", "gü")
	for _, stem := range ptSoundedUStems {
		word = strings.ReplaceAll(word, stem, sounded.Replace(stem))
	}
	for _, stem := range ptEquStems {
		if strings.HasPrefix(word, stem) {
			word = "eqü" + strings.TrimPrefix(word, "equ")
		}
	}
	return word
}

var (
	ptSmallPattern   = regexp.MustCompile(`^(.+[aeouãáéóíúê])(zinh[oa]s?)$`)
	ptNotAdverb      = []string{"ator", "imple", "comple", "suple", "incre", "excre", "cle", "incle", "vee", "orna", "funda", "regula", "parla"}
	ptNotSmall       = []string{"vi", "co", "avi", "so", "rapa", "arro"}
	ptStemAntepenult = regexp.MustCompile(`([aeiou])([^aeiou]+(?:ica|ima|ula|ia|ua|ea))$`)
	ptStemIda        = regexp.MustCompile(`^(?:r|t|v|n|l|p|pl|s|est|c|espl)([aeiou])((?:p|m|l|t|mp|c|g|nd)ida)$`)
	ptStemPenult     = regexp.MustCompile(`([aiu])(vel|cil|til|gil|bil)$`)
	ptFinalStemIa    = regexp.MustCompile(`(fr|sad|tard|vaz|brav|sombr|mac)ia$`)
)

func ptCompound(word string) (stem, suffix string, ok bool) {
	if stem, ok = strings.CutSuffix(word, "mente"); ok {
		last, _ := utf8.DecodeLastRuneInString(stem)
		if utf8.RuneCountInString(stem) < 3 || !strings.ContainsRune("aelzrms", last) || slices.Contains(ptNotAdverb, stem) {
			return "", "", false
		}
		return ptAdverbStem(stem), "mente", true
	}
	if parts := ptSmallPattern.FindStringSubmatch(word); parts != nil && !slices.Contains(ptNotSmall, parts[1]) {
		return parts[1], parts[2], true
	}
	return "", "", false
}

func ptAdverbStem(stem string) string {
	if ptFinalStemIa.MatchString(stem) || strings.ContainsAny(stem, "áéíóúâêôãõ") {
		return stem
	}
	var at []int
	for _, pattern := range []*regexp.Regexp{ptStemAntepenult, ptStemPenult, ptStemIda} {
		if at = pattern.FindStringSubmatchIndex(stem); at != nil {
			break
		}
	}
	if at == nil {
		return stem
	}
	accents := map[string]string{"a": "á", "e": "é", "i": "í", "o": "ó", "u": "ú"}
	if next := stem[at[3]]; next == 'm' || next == 'n' {
		accents["a"], accents["e"], accents["o"] = "â", "ê", "ô"
	}
	return stem[:at[2]] + accents[stem[at[2]:at[3]]] + stem[at[3]:]
}
