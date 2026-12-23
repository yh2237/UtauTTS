package phonemizer

import (
	"fmt"
	"slices"
	"strings"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

func init() {
	// 最初に登録したen-arpasingを英語の既定とする。
	Register(englishARPAsingPhonemizer{})
	Register(englishSyllablePhonemizer{id: linguistics.PhonemizerEnglishDelta, symbols: deltaEnglishSymbols, spacedStart: true})
	Register(englishSyllablePhonemizer{id: linguistics.PhonemizerEnglishVCCV, symbols: vccvEnglishSymbols, spacedStart: false})
	Register(englishCVPhonemizer{})
}

var deltaEnglishSymbols = map[string][]string{
	"aa": {"A", "Q"}, "ae": {"{"}, "ah": {"V", "@"}, "ao": {"O", "Q"}, "ax": {"@", "V"},
	"aw": {"aU", "au"}, "ay": {"aI", "ai"}, "eh": {"E", "e"}, "er": {"3"},
	"ey": {"eI", "ei"}, "ih": {"I", "i"}, "iy": {"i"}, "ow": {"oU", "o"},
	"oy": {"OI", "oi"}, "uh": {"U"}, "uw": {"u"},
	"b": {"b"}, "ch": {"tS", "ch"}, "d": {"d"}, "dh": {"D", "dh"}, "dx": {"d", "dd"},
	"f": {"f"}, "g": {"g"}, "hh": {"h"}, "jh": {"dZ", "j"}, "k": {"k"},
	"l": {"l"}, "m": {"m"}, "n": {"n"}, "ng": {"N", "ng"}, "p": {"p"},
	"r": {"r"}, "s": {"s"}, "sh": {"S", "sh"}, "t": {"t"}, "th": {"T", "th"},
	"v": {"v"}, "w": {"w"}, "y": {"j", "y"}, "z": {"z"}, "zh": {"Z", "zh"},
}

var vccvEnglishSymbols = map[string][]string{
	"aa": {"a"}, "ae": {"@"}, "ah": {"u"}, "ao": {"9"}, "ax": {"x"},
	"aw": {"8"}, "ay": {"I"}, "eh": {"e"}, "er": {"3"},
	"ey": {"A"}, "ih": {"i"}, "iy": {"E"}, "ow": {"O"},
	"oy": {"Q"}, "uh": {"6"}, "uw": {"o"},
	"b": {"b"}, "ch": {"ch"}, "d": {"d", "dd"}, "dh": {"dh"}, "dx": {"dd", "d"}, "f": {"f"},
	"g": {"g"}, "hh": {"h"}, "jh": {"j"}, "k": {"k"}, "l": {"l"},
	"m": {"m"}, "n": {"n"}, "ng": {"ng"}, "p": {"p"}, "r": {"r"},
	"s": {"s"}, "sh": {"sh"}, "t": {"t"}, "th": {"th"}, "v": {"v"},
	"w": {"w"}, "y": {"y"}, "z": {"z"}, "zh": {"zh"},
}

type englishARPAsingPhonemizer struct{}

// OpenUtauのArpasingPhonemizer.LoadVowelFallbacksと同じ代替。
var arpasingVowelFallbacks = map[string][]string{
	"aa": {"ah", "ae"}, "ae": {"ah", "aa"}, "ah": {"aa", "ae"}, "ao": {"ow"}, "ow": {"ao"},
	"eh": {"ae"}, "ih": {"iy"}, "iy": {"ih"}, "uh": {"uw"}, "uw": {"uh"}, "aw": {"ao"},
}

func (englishARPAsingPhonemizer) ID() string       { return linguistics.PhonemizerEnglish }
func (englishARPAsingPhonemizer) Language() string { return linguistics.LanguageEnglish }

func (englishARPAsingPhonemizer) Aliases(utterance linguistics.Utterance, _ voicebank.PresampConfig) ([]voicebank.AliasHints, error) {
	hints := make([]voicebank.AliasHints, len(utterance.Morae))
	previous := "-"
	lastNonPause := -1
	for i, mora := range utterance.Morae {
		if mora.Pause {
			if lastNonPause >= 0 && i > 0 && !utterance.Morae[i-1].Pause {
				last := utterance.Morae[lastNonPause].Text
				hints[lastNonPause].Endings = [][]string{{last + " -", last + "-"}}
			}
			previous = "-"
			continue
		}
		symbol := mora.Text
		// OpenUtauのLatinDiphonePhonemizerと同じく、音源にある最初の別名を使う。
		candidates := []string{previous + " " + symbol}
		for _, fallback := range arpasingVowelFallbacks[symbol] {
			candidates = append(candidates, previous+" "+fallback)
		}
		candidates = append(candidates, "- "+symbol, symbol)
		hints[i] = voicebank.AliasHints{Main: uniqueStrings(candidates), MainFirstAvailable: true}
		previous = symbol
		lastNonPause = i
	}
	if len(utterance.Morae) > 0 && !utterance.Morae[len(utterance.Morae)-1].Pause && lastNonPause >= 0 {
		last := utterance.Morae[lastNonPause].Text
		hints[lastNonPause].Endings = [][]string{{last + " -", last + "-"}}
	}
	return hints, nil
}

type englishCVPhonemizer struct{}

func (englishCVPhonemizer) ID() string       { return linguistics.PhonemizerEnglishCV }
func (englishCVPhonemizer) Language() string { return linguistics.LanguageEnglish }

func (englishCVPhonemizer) Aliases(utterance linguistics.Utterance, _ voicebank.PresampConfig) ([]voicebank.AliasHints, error) {
	morae := utterance.Morae
	hints := make([]voicebank.AliasHints, len(morae))
	for i, m := range morae {
		if m.Pause {
			continue
		}
		start := i == 0 || morae[i-1].Pause
		end := i+1 == len(morae) || morae[i+1].Pause
		symbol := m.Text
		candidates := cvConsonantAliases(symbol, start)
		if m.Vowel != "" {
			candidates = cvVowelAliases(symbol, start)
		}
		h := &hints[i]
		if !start && !end && m.Vowel == "" && morae[i-1].WordIndex == m.WordIndex {
			candidates = append([]string{morae[i-1].Text + " " + symbol}, candidates...)
		}
		if end {
			tail := []string{symbol + " -", symbol + "-"}
			if m.Vowel == "" && cvStop(symbol) {
				if !start && morae[i-1].Vowel != "" {
					v := morae[i-1].Vowel
					tail = append([]string{v + " " + symbol + "-", v + symbol + " -"}, tail...)
				}
				candidates = append(tail, candidates...)
			} else {
				h.Endings = [][]string{tail}
			}
		}
		h.Main = candidates
		h.MainFirstAvailable = true
	}
	return hints, nil
}

func cvStop(symbol string) bool {
	switch symbol {
	case "p", "b", "t", "d", "k", "g", "ch", "jh", "dx", "q":
		return true
	}
	return false
}

func cvVowelAliases(vowel string, phraseStart bool) []string {
	if phraseStart {
		return uniqueStrings([]string{"-" + vowel, "- " + vowel, vowel})
	}
	return uniqueStrings([]string{"-" + vowel, vowel, "- " + vowel})
}

func cvConsonantAliases(consonant string, phraseStart bool) []string {
	if phraseStart {
		return uniqueStrings([]string{"- " + consonant, "-" + consonant, consonant})
	}
	return uniqueStrings([]string{consonant, "-" + consonant, "- " + consonant})
}

type englishSyllablePhonemizer struct {
	id          string
	symbols     map[string][]string
	spacedStart bool
}

func (p englishSyllablePhonemizer) ID() string       { return p.id }
func (p englishSyllablePhonemizer) Language() string { return linguistics.LanguageEnglish }

func (p englishSyllablePhonemizer) Aliases(utterance linguistics.Utterance, presamp voicebank.PresampConfig) ([]voicebank.AliasHints, error) {
	morae := utterance.Morae
	hints := make([]voicebank.AliasHints, len(morae))
	var previousVowels []string
	var prevCoda []string
	phraseStart := true

	for _, mora := range morae {
		for _, phone := range mora.Phones {
			if !mora.Pause && len(p.symbols[phone.Symbol]) == 0 {
				return nil, fmt.Errorf("unsupported ARPAbet phoneme %q", phone.Symbol)
			}
		}
	}
	for i, mora := range morae {
		if mora.Pause {
			previousVowels, prevCoda, phraseStart = nil, nil, true
			continue
		}
		onset, vowel, coda := syllablePhonesSplit(mora)
		vowels := englishSyllableVowels(vowel, mora.StressKnown, mora.Stress, p.symbols)
		if len(vowels) == 0 {
			return nil, fmt.Errorf("unsupported ARPAbet phoneme %q", vowel)
		}

		var main, transitions spannedAliases
		if p.spacedStart {
			main.merge(p.glottalAliases(previousVowels, onset, vowels))
		} else {
			main.merge(vccvPalatalAliases(onset, vowels))
		}
		if len(onset) == 0 {
			if len(prevCoda) > 0 {
				main.merge(p.mainAliases(prevCoda[len(prevCoda)-1:], vowels))
			}
			main.merge(englishVowelPairAliases(previousVowels, vowels))
			if !p.spacedStart {
				main.merge(vccvGlideAliases(previousVowels, vowels))
			}
		}
		if len(prevCoda) > 0 && sameStrings(onset, []string{"y"}) {
			main.merge(p.mainAliases([]string{prevCoda[len(prevCoda)-1], "y"}, vowels))
		}
		main.merge(p.mainAliases(onset, vowels))
		if phraseStart {
			prefix := "-"
			if p.spacedStart {
				prefix = "- "
			}
			plain := main
			main = plain.withPrefix(prefix)
			main.merge(plain)
		}
		if len(onset) > 0 {
			transitions.merge(p.vowelConsonantAliases(previousVowels, onset))
		}
		if len(onset) > 1 {
			transitions.merge(p.onsetClusterAliases(onset, phraseStart))
		}
		phraseStart = false
		hint := voicebank.AliasHints{
			Main:               main.names,
			MainKinds:          repeatAliasKind("cv", len(main.names)),
			MainSpans:          main.spans,
			Transition:         transitions.names,
			TransitionSpans:    transitions.spans,
			MainFirstAvailable: true,
		}

		phraseEnd := i+1 == len(morae) || morae[i+1].Pause
		var nextOnset []string
		if !phraseEnd {
			nextOnset, _, _ = syllablePhonesSplit(morae[i+1])
		}
		var endings []spannedAliases
		switch {
		case len(coda) > 0:
			endings, hint.EndingPhones = p.codaAliases(vowel, vowels, coda, nextOnset, phraseEnd)
		case phraseEnd:
			var release spannedAliases
			release.add(0, 1, 0, englishEndingAliases(vowels, presamp)...)
			endings = []spannedAliases{release}
		case len(nextOnset) > 1:
			endings = []spannedAliases{p.rhymeAliases(vowel, vowels, nextOnset[:1], false)}
		}
		for _, ending := range endings {
			hint.Endings = append(hint.Endings, ending.names)
			hint.EndingSpans = append(hint.EndingSpans, ending.spans)
		}

		hints[i] = hint
		if len(coda) > 0 {
			previousVowels = nil
		} else {
			previousVowels = vowels
		}
		prevCoda = coda
	}
	return hints, nil
}

type spannedAliases struct {
	names []string
	spans []voicebank.PhoneSpan
}

func (a *spannedAliases) add(first, boundary, last int, names ...string) {
	for _, name := range names {
		if name == "" || slices.Contains(a.names, name) {
			continue
		}
		a.names = append(a.names, name)
		a.spans = append(a.spans, voicebank.PhoneSpan{First: first, Boundary: boundary, Last: last, Release: boundary > last || strings.HasSuffix(name, "-")})
	}
}

func (a *spannedAliases) merge(other spannedAliases) {
	for i, name := range other.names {
		span := other.spans[i]
		a.add(span.First, span.Boundary, span.Last, name)
	}
}

func (a spannedAliases) withPrefix(prefix string) spannedAliases {
	return spannedAliases{names: prefixed(prefix, a.names), spans: append([]voicebank.PhoneSpan(nil), a.spans...)}
}

func vccvPalatalAliases(onset, vowels []string) spannedAliases {
	var result spannedAliases
	switch n := len(onset); {
	case n > 0 && onset[n-1] == "hh" && len(vowels) == 1 && vowels[0] == "E":
		result.add(-1, 0, 0, "hhE")
	case n > 1 && onset[n-2] == "hh" && onset[n-1] == "y":
		result.add(-2, 0, 0, prefixed("hhy", vowels)...)
	}
	return result
}

func vccvGlideAliases(previous, vowels []string) spannedAliases {
	var result spannedAliases
	for _, left := range previous {
		glide := ""
		switch left {
		case "o", "O", "8":
			glide = "w"
		case "A", "I", "E", "Q", "i":
			glide = "y"
		case "3":
			glide = "r"
		}
		if glide != "" && !slices.Contains(vowels, left) {
			result.add(-1, 0, 0, prefixed(glide, vowels)...)
		}
	}
	return result
}

func (p englishSyllablePhonemizer) glottalAliases(previous, onset, vowels []string) spannedAliases {
	var result spannedAliases
	n := len(onset)
	if n == 0 || onset[0] != "hh" {
		return result
	}
	names := combineEnglishAliases(onset, vowels, p.symbols)
	for _, left := range previous {
		result.add(-n-1, 0, 0, prefixed(left+" ", names)...)
	}
	result.add(-n, 0, 0, names...)
	if n > 1 {
		result.add(-n, 0, 0, prefixed("- ", names)...)
	}
	return result
}

func prefixed(prefix string, values []string) []string {
	result := make([]string, len(values))
	for i, value := range values {
		result[i] = prefix + value
	}
	return result
}

func suffixed(values []string, suffix string) []string {
	result := make([]string, len(values))
	for i, value := range values {
		result[i] = value + suffix
	}
	return result
}

func syllablePhonesSplit(mora linguistics.Mora) (onset []string, vowel string, coda []string) {
	for _, phone := range mora.Phones {
		switch phone.Role {
		case "onset":
			onset = append(onset, phone.Symbol)
		case "coda":
			coda = append(coda, phone.Symbol)
		case "nucleus":
			if vowel == "" {
				vowel = phone.Symbol
			}
		}
	}
	if vowel == "" {
		vowel = mora.Vowel
	}
	return onset, vowel, coda
}

// CMUdictのAH0は曖昧母音として扱い AXエイリアスを優先する。
func englishSyllableVowels(vowel string, stressKnown bool, stress int, symbols map[string][]string) []string {
	if vowel == "ah" && stressKnown && stress == 0 {
		return uniqueStrings(append(append([]string(nil), symbols["ax"]...), symbols["ah"]...))
	}
	return symbols[vowel]
}

func englishEndingAliases(vowels []string, config voicebank.PresampConfig) []string {
	var result []string
	for _, vowel := range vowels {
		for _, format := range config.Endings {
			result = append(result, strings.ReplaceAll(format, "%v%", vowel))
		}
		result = append(result, vowel+" -", vowel+"-")
	}
	return uniqueStrings(result)
}

func (p englishSyllablePhonemizer) codaAliases(vowel string, vowels, coda, nextOnset []string, phraseEnd bool) (endings []spannedAliases, phones [][]string) {
	endings = append(endings, p.rhymeAliases(vowel, vowels, coda, phraseEnd))
	phones = append(phones, append([]string(nil), coda[:1]...))
	consonants := append(append([]string(nil), coda...), nextOnset...)
	for first := 1; first <= len(coda); first++ {
		var cluster spannedAliases
		for last := len(consonants); last > first; last-- {
			cluster.merge(p.clusterAliases(consonants, first, last, phraseEnd))
		}
		if first > 1 {
			for _, symbol := range p.symbols[coda[first-1]] {
				cluster.add(first, first, first, symbol+"-", symbol)
			}
		}
		if len(cluster.names) > 0 {
			endings = append(endings, cluster)
			phones = append(phones, append([]string(nil), coda[first:]...))
		}
	}
	return endings, phones
}

func (p englishSyllablePhonemizer) rhymeAliases(vowel string, vowels, coda []string, phraseEnd bool) spannedAliases {
	var result spannedAliases
	boundary := 1
	if !p.spacedStart {
		vowels = vccvRhymeVowels(vowel, coda[0], vowels)
		if sameStrings(coda, []string{"s", "p"}) {
			for _, left := range vowels {
				result.add(0, 1, 2, left+" sp", left+"sp")
			}
		}
		for last := len(coda); last > 1; last-- {
			for _, left := range vowels {
				names := prefixed(left, p.spellings(coda[:last]))
				if phraseEnd {
					result.add(0, 2, last, suffixed(names, "-")...)
				}
				result.add(0, 2, last, names...)
			}
		}
		if coda[0] == "l" || coda[0] == "r" {
			boundary = 2
		}
	}
	if (phraseEnd || coda[0] == "ch" || coda[0] == "jh") && len(coda) == 1 {
		for _, left := range vowels {
			for _, right := range p.symbols[coda[0]] {
				result.add(0, boundary, 1, left+" "+right+"-", left+right+"-")
			}
		}
	}
	for _, left := range vowels {
		for _, right := range p.symbols[coda[0]] {
			result.add(0, 1, 1, left+" "+right, left+right)
		}
	}
	return result
}

func vccvRhymeVowels(vowel, coda string, vowels []string) []string {
	if vowel == "ih" && coda == "ng" {
		return append([]string{"1"}, vowels...)
	}
	symbol := ""
	switch vowel + " " + coda {
	case "ae m", "ae n":
		symbol = "&"
	case "ae ng", "eh r":
		symbol = "A"
	case "aa ng", "ao ng", "aa l":
		symbol = "9"
	case "ao r", "ow l":
		symbol = "0"
	case "ih r":
		symbol = "E"
	case "uh r":
		symbol = "o"
	default:
		return vowels
	}
	return append(append([]string(nil), vowels...), symbol)
}

func (p englishSyllablePhonemizer) clusterAliases(consonants []string, first, last int, phraseEnd bool) spannedAliases {
	whole := p.spellings(consonants[first-1 : last])
	var spaced []string
	for _, left := range p.spellings(consonants[first-1 : first]) {
		spaced = append(spaced, prefixed(left+" ", p.spellings(consonants[first:last]))...)
	}
	if consonants[first-1] == "ng" && velarStop(consonants[first]) {
		spaced = append(spaced, prefixed("n ", p.spellings(consonants[first:last]))...)
	}
	names := append(spaced, whole...)
	var result spannedAliases
	if phraseEnd {
		result.add(first, first+1, last, suffixed(names, "-")...)
	}
	result.add(first, first+1, last, names...)
	result.add(first, first+1, last, suffixed(names, "-")...)
	return result
}

func (p englishSyllablePhonemizer) spellings(consonants []string) []string {
	type spelling struct{ text, last string }
	result := []spelling{{}}
	for i, consonant := range consonants {
		symbols := p.symbols[consonant]
		if consonant == "ng" && i+1 < len(consonants) && velarStop(consonants[i+1]) {
			symbols = append(append([]string(nil), symbols...), "n")
		}
		var next []spelling
		for _, left := range result {
			for _, symbol := range symbols {
				if left.last == "" || !p.isSymbol(left.last+symbol) {
					next = append(next, spelling{left.text + symbol, symbol})
				}
			}
		}
		result = next
	}
	texts := make([]string, len(result))
	for i, item := range result {
		texts[i] = item.text
	}
	return texts
}

func (p englishSyllablePhonemizer) isSymbol(value string) bool {
	for _, symbols := range p.symbols {
		if slices.Contains(symbols, value) {
			return true
		}
	}
	return false
}

func velarStop(consonant string) bool { return consonant == "k" || consonant == "g" }

func combineEnglishAliases(onset []string, vowels []string, symbols map[string][]string) []string {
	aliases := []string{""}
	for _, phoneme := range append(append([]string(nil), onset...), "") {
		values := vowels
		if phoneme != "" {
			values = symbols[phoneme]
		}
		next := make([]string, 0, len(aliases)*len(values))
		for _, left := range aliases {
			for _, right := range values {
				next = append(next, left+right)
			}
		}
		aliases = next
	}
	return aliases
}

func (p englishSyllablePhonemizer) mainAliases(onset, vowels []string) spannedAliases {
	var result spannedAliases
	for start := 0; start < max(1, len(onset)); start++ {
		result.add(start-len(onset), 0, 0, combineEnglishAliases(onset[start:], vowels, p.symbols)...)
	}
	return result
}

func (p englishSyllablePhonemizer) onsetClusterAliases(onset []string, phraseStart bool) spannedAliases {
	n := len(onset)
	var result spannedAliases
	for _, cluster := range combineEnglishAliases(onset, []string{""}, p.symbols) {
		if phraseStart {
			result.add(-n, -1, -1, "- "+cluster, "-"+cluster)
		}
		result.add(-n, -1, -1, cluster)
	}
	for _, left := range combineEnglishAliases(onset[:1], []string{""}, p.symbols) {
		for _, right := range combineEnglishAliases(onset[1:], []string{""}, p.symbols) {
			result.add(-n, 1-n, -1, left+" "+right, left+right)
		}
	}
	return result
}

func (p englishSyllablePhonemizer) vowelConsonantAliases(previous, onset []string) spannedAliases {
	n := len(onset)
	var result spannedAliases
	for _, vowel := range previous {
		result.add(-n-1, -n, -1, prefixed(vowel+" ", combineEnglishAliases(onset, []string{""}, p.symbols))...)
	}
	return result
}

func englishVowelPairAliases(previous, vowels []string) spannedAliases {
	var result spannedAliases
	for _, left := range previous {
		for _, right := range vowels {
			result.add(-1, 0, 0, left+" "+right+"-", left+right+"-", left+" "+right, left+right)
		}
	}
	return result
}

func sameStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

func uniqueStrings(values []string) []string {
	seen := map[string]bool{}
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value != "" && !seen[value] {
			seen[value] = true
			result = append(result, value)
		}
	}
	return result
}

func repeatAliasKind(kind string, count int) []string {
	result := make([]string, count)
	for index := range result {
		result[index] = kind
	}
	return result
}
