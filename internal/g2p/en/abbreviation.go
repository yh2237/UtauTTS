package en

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	beforeName        = 'A'
	beforeStarter     = 'T'
	beforeLowercase   = 'a'
	beforeDigit       = '0'
	beforeSentenceEnd = '.'
)

type englishAbbreviation struct {
	word   string
	before string
	final  bool
}

var (
	abbreviationPattern = regexp.MustCompile(`\pL+(?:\.\pL)*\.`)
	clockSuffixPattern  = regexp.MustCompile(`([0-9])\s*([AaPp])([Mm])\b`)
)

var englishAbbreviations = map[string][]englishAbbreviation{
	"mr":     {{"Mr", "ATa0", false}},
	"mrs":    {{"Mrs", "ATa0", false}},
	"ms":     {{"Ms", "ATa0", false}},
	"dr":     {{"Dr", "ATa0", false}},
	"prof":   {{"Professor", "ATa0", false}},
	"gen":    {{"General", "A", false}},
	"col":    {{"Colonel", "A", false}},
	"maj":    {{"Major", "A", false}},
	"capt":   {{"Captain", "A", false}},
	"lt":     {{"Lieutenant", "A", false}},
	"sgt":    {{"Sergeant", "A", false}},
	"rev":    {{"Reverend", "A", false}},
	"hon":    {{"Honorable", "A", false}},
	"gov":    {{"Governor", "A", false}},
	"sen":    {{"Senator", "A", false}},
	"rep":    {{"Representative", "A", false}},
	"pres":   {{"President", "A", false}},
	"mt":     {{"Mount", "A", false}},
	"ft":     {{"Fort", "A", false}},
	"st":     {{"Saint", "A", false}, {"Street", "a0", true}},
	"ave":    {{"Avenue", "Aa0", true}},
	"blvd":   {{"Boulevard", "Aa0", true}},
	"rd":     {{"Road", "Aa0", true}},
	"jr":     {{"Jr", "Aa0", true}},
	"sr":     {{"Sr", "Aa0", true}},
	"ph.d":   {{"PhD", "Aa0", true}},
	"inc":    {{"Inc", "Aa0", true}},
	"ltd":    {{"Ltd", "Aa0", true}},
	"corp":   {{"Corp", "Aa0", true}},
	"co":     {{"Company", "Aa0", true}},
	"dept":   {{"Department", "Aa0", true}},
	"approx": {{"approximately", "Aa0", true}},
	"vs":     {{"versus", "ATa0", true}},
	"etc":    {{"etc", "a0", true}},
	"e.g":    {{"e.g", "ATa0", true}},
	"i.e":    {{"i.e", "ATa0", true}},
	"no":     {{"number", "0", false}},
	"nos":    {{"numbers", "0", false}},
	"vol":    {{"volume", "0", false}},
	"fig":    {{"figure", "0", false}},
	"figs":   {{"figures", "0", false}},
	"ch":     {{"chapter", "0", false}},
	"p":      {{"page", "0", false}},
	"pp":     {{"pages", "0", false}},
	"jan":    {{"January", "a0", false}},
	"feb":    {{"February", "a0", true}},
	"mar":    {{"March", "a0", false}},
	"apr":    {{"April", "a0", true}},
	"jun":    {{"June", "a0", false}},
	"jul":    {{"July", "a0", true}},
	"aug":    {{"August", "a0", true}},
	"sep":    {{"September", "a0", true}},
	"sept":   {{"September", "a0", true}},
	"oct":    {{"October", "a0", true}},
	"nov":    {{"November", "a0", true}},
	"dec":    {{"December", "a0", true}},
}

var englishSentenceStarters = wordSet(`a after also an and are as at because before but by can did do does for from
	he her here his how however i if in is it its let many maybe my no not now of on one or our please she since so
	some that the their then there these they this those to was we were what when where which while who why will with
	yes yet you your`)

var englishClockFollowers = wordSet(`monday tuesday wednesday thursday friday saturday sunday january february march
	april may june july august september october november december eastern central mountain pacific greenwich
	et est edt ct cst cdt mt mst mdt pt pst pdt gmt utc jst bst cet`)

var englishLabelNouns = wordSet(`appendix block building category chapter class exhibit figure gate grade group
	hepatitis item letter level model option part phase plan platform point room section step table team type vitamin
	zone`)

func wordSet(words string) map[string]bool {
	set := map[string]bool{}
	for _, word := range strings.Fields(words) {
		set[word] = true
	}
	return set
}

func expandAbbreviations(text string) string {
	text = clockSuffixPattern.ReplaceAllString(text, "$1 $2.$3")
	var b strings.Builder
	last := 0
	for _, span := range abbreviationPattern.FindAllStringIndex(text, -1) {
		b.WriteString(text[last:span[0]])
		last = span[1]
		next, _ := utf8.DecodeRuneInString(text[last:])
		if unicode.IsLower(next) {
			b.WriteString(text[span[0]:last])
			continue
		}
		b.WriteString(expandAbbreviation(text[:span[0]], text[span[0]:last], text[last:]))
		if unicode.IsUpper(next) {
			b.WriteByte(' ')
		}
	}
	b.WriteString(text[last:])
	return b.String()
}

func expandAbbreviation(preceding, abbreviation, following string) string {
	name := strings.TrimSuffix(abbreviation, ".")
	key := strings.ToLower(name)
	kind, next := followingKind(following)
	if options := englishAbbreviations[key]; options != nil {
		for _, option := range options {
			if strings.ContainsRune(option.before, kind) && (option.before != "A" || startsUpper(name)) {
				return option.word
			}
			if option.final && (kind == beforeSentenceEnd || kind == beforeStarter) {
				return option.word + "."
			}
		}
		return abbreviation
	}
	letters := isDottedLetters(name)
	switch {
	case !letters && (len(name) != 1 || name == "I" || !startsUpper(name) || endsWithLabelNoun(preceding)):
		return abbreviation
	case kind == beforeSentenceEnd || kind == beforeStarter:
		return abbreviation
	case !letters && kind != beforeName:
		return abbreviation
	case (key == "a.m" || key == "p.m") && kind == beforeName && !englishClockFollowers[next]:
		return abbreviation
	}
	return name
}

func followingKind(text string) (rune, string) {
	for i, r := range text {
		switch {
		case r == '\n':
			return beforeSentenceEnd, ""
		case unicode.IsSpace(r) || strings.ContainsRune(`"'()[]“”‘’`, r):
			continue
		case unicode.IsDigit(r):
			return beforeDigit, ""
		case unicode.IsUpper(r):
			word := text[i:]
			if end := strings.IndexFunc(word, func(r rune) bool { return !unicode.IsLetter(r) }); end >= 0 {
				word = word[:end]
			}
			word = strings.ToLower(word)
			if englishSentenceStarters[word] {
				return beforeStarter, word
			}
			return beforeName, word
		case strings.ContainsRune(".!?。！？", r):
			return beforeSentenceEnd, ""
		}
		return beforeLowercase, ""
	}
	return beforeSentenceEnd, ""
}

func endsWithLabelNoun(text string) bool {
	text = strings.TrimRightFunc(text, unicode.IsSpace)
	word := text[strings.LastIndexFunc(text, func(r rune) bool { return !unicode.IsLetter(r) })+1:]
	return englishLabelNouns[strings.ToLower(word)]
}

func startsUpper(word string) bool {
	r, _ := utf8.DecodeRuneInString(word)
	return unicode.IsUpper(r)
}

func isDottedLetters(word string) bool {
	parts := strings.Split(word, ".")
	for _, part := range parts {
		if utf8.RuneCountInString(part) != 1 {
			return false
		}
	}
	return len(parts) > 1
}
