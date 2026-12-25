package phonemizer

import (
	"fmt"
	"slices"
	"strings"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

type spanishPhonemizer struct{}

func (spanishPhonemizer) ID() string       { return linguistics.PhonemizerSpanish }
func (spanishPhonemizer) Language() string { return linguistics.LanguageSpanish }

var spanishSymbols = map[string][]string{
	"p": {"p"}, "t": {"t"}, "k": {"k", "c"}, "b": {"b", "v"}, "β": {"b", "v"}, "d": {"d"}, "ð": {"d"}, "ɡ": {"g"}, "ɣ": {"g"},
	"f": {"f"}, "θ": {"z", "s"}, "s": {"s"}, "x": {"j", "h", "x"}, "ʧ": {"ch"}, "ʝ": {"y", "ll"}, "ʎ": {"ll", "y"},
	"m": {"m"}, "n": {"n"}, "ŋ": {"n", "ng"}, "ɲ": {"nn", "ñ", "nh", "ny", "n"}, "l": {"l"}, "ɾ": {"4", "r"}, "r": {"rr", "r"},
	"w": {"w", "u"}, "j": {"y", "i"},
}

var spanishFrontSymbols = map[string][]string{
	"k": {"k", "qu"}, "ɡ": {"gu", "g"}, "ɣ": {"gu", "g"}, "θ": {"z", "c", "s"},
}

var spanishClusters = map[string][]string{"ps": {"ps"}, "bs": {"ps", "bs"}, "βs": {"ps", "bs"}, "ðs": {"ds"}, "ds": {"ds"}, "ts": {"ds", "ts"}, "ɣs": {"ks"}}

const (
	spanishVowels     = "aeiou"
	spanishGlideShare = 0.35
)

func spanishVowel(symbol string) string {
	switch symbol {
	case "j":
		return "i"
	case "w":
		return "u"
	}
	if strings.Contains(spanishVowels, symbol) {
		return symbol
	}
	return ""
}

func spanishSpellings(consonants []string, vowel string) []string {
	result := []string{""}
	for i, consonant := range consonants {
		symbols := spanishSymbols[consonant]
		next := vowel
		if i+1 < len(consonants) {
			next = map[string]string{"j": "i"}[consonants[i+1]]
		}
		if front := spanishFrontSymbols[consonant]; front != nil && (next == "e" || next == "i") {
			symbols = front
		} else if consonant == "r" && vowel != "" {
			symbols = []string{"rr", "R", "r"}
		}
		var spellings []string
		for _, left := range result {
			for _, symbol := range symbols {
				spellings = append(spellings, left+symbol)
			}
		}
		result = spellings
	}
	return suffixed(result, vowel)
}

func (spanishPhonemizer) Aliases(utterance linguistics.Utterance, config voicebank.AliasConfig) ([]voicebank.AliasHints, error) {
	morae := utterance.Morae
	hints := make([]voicebank.AliasHints, len(morae))
	for start := 0; start < len(morae); {
		if morae[start].Pause {
			start++
			continue
		}
		end := start
		b := spanishBuilder{has: config.Has}
		for ; end < len(morae) && !morae[end].Pause; end++ {
			for _, phone := range morae[end].Phones {
				if spanishSymbols[phone.Symbol] == nil && spanishVowel(phone.Symbol) == "" {
					return nil, fmt.Errorf("unsupported Spanish phoneme %q", phone.Symbol)
				}
				b.phones = append(b.phones, phone)
			}
		}
		b.build()
		assignPieces(hints[start:end], morae[start:end], b.pieces)
		start = end
	}
	return hints, nil
}

type spanishBuilder struct {
	has    func(string) bool
	phones []linguistics.Phone
	pieces []aliasPiece
}

func (b *spanishBuilder) available(names []string) bool {
	return b.has != nil && slices.ContainsFunc(names, b.has)
}

func (b *spanishBuilder) add(first, boundary, last int, names ...string) {
	b.pieces = append(b.pieces, aliasPiece{names: uniqueStrings(names), first: first, boundary: boundary, last: last})
}

func (b *spanishBuilder) addAvailable(first, boundary, last int, names ...string) bool {
	if !b.available(names) {
		return false
	}
	b.add(first, boundary, last, names...)
	return true
}

func (b *spanishBuilder) build() {
	previous := ""
	for i := 0; i < len(b.phones); {
		run := i
		for run < len(b.phones) && b.phones[run].Role != "nucleus" && !(b.phones[run].Role == "coda" && spanishVowel(b.phones[run].Symbol) != "") {
			run++
		}
		if run == len(b.phones) {
			b.coda(previous, i, run, true)
			return
		}
		vowel := spanishVowel(b.phones[run].Symbol)
		if run == i {
			b.vowel(previous, vowel, i)
		} else {
			b.syllable(previous, vowel, i, run)
		}
		previous = vowel
		i = run + 1
	}
	last := len(b.phones) - 1
	b.release(last, previous)
}

func (b *spanishBuilder) release(last int, spellings ...string) {
	names := append(append(suffixed(spellings, " -"), suffixed(spellings, "-")...), suffixed(spellings, " R")...)
	if b.addAvailable(last, last+1, last, names...) {
		b.pieces[len(b.pieces)-1].release = true
	}
}

func (b *spanishBuilder) vowel(previous, vowel string, at int) {
	if previous == "" {
		b.add(at, at, at, "- "+vowel, "-"+vowel, vowel)
	} else if !b.addAvailable(at-1, at, at, previous+" "+vowel, previous+vowel) {
		b.add(at, at, at, vowel, "- "+vowel)
	}
}

func (b *spanishBuilder) syllable(previous, vowel string, start, nucleus int) {
	symbols := make([]string, nucleus-start)
	linking := len(symbols) - 1
	for i := range symbols {
		symbols[i] = b.phones[start+i].Symbol
		if b.phones[start+i].Role == "onset" {
			linking = min(linking, i)
		}
	}
	for first := linking; first < len(symbols); first++ {
		names := spanishSpellings(symbols[first:], vowel)
		onset := start + first
		glide := spanishVowel(symbols[len(symbols)-1])
		if glide != "" && first+1 == len(symbols) && first > linking {
			b.syllable(previous, glide, start, nucleus-1)
			b.vowel(glide, vowel, nucleus)
			return
		}
		if first == 0 && previous == "" && b.addAvailable(onset, nucleus, nucleus, append(append(prefixed("- ", names), prefixed("-", names)...), names...)...) {
			return
		}
		if first == 0 && previous != "" && b.addAvailable(onset-1, nucleus, nucleus, append(prefixed(previous+" ", names), prefixed(previous, names)...)...) {
			return
		}
		if first > 0 {
			var linked []string
			for _, left := range spanishCodaSymbols(symbols[first-1], symbols[first]) {
				linked = append(linked, prefixed(left+" ", names)...)
			}
			if b.available(linked) {
				b.coda(previous, start, onset, false)
				b.add(onset-1, nucleus, nucleus, linked...)
				return
			}
		}
		palatal := map[string]string{"i": "j", "u": "w"}[vowel]
		single := first+1 == len(symbols) && glide == ""
		if !b.available(names) && single && palatal != "" {
			var glided []string
			for _, next := range "eaou" {
				glided = append(glided, spanishSpellings([]string{symbols[first], palatal}, string(next))...)
			}
			if b.available(glided) {
				b.approach(previous, first, start, onset)
				b.add(onset, nucleus, nucleus, glided...)
				b.add(nucleus, nucleus, nucleus, vowel, "- "+vowel)
				b.pieces[len(b.pieces)-1].part = spanishGlideShare
				return
			}
		}
		if b.available(names) || first+1 == len(symbols) {
			b.approach(previous, first, start, onset)
			b.add(onset, nucleus, nucleus, names...)
			return
		}
	}
}

func (b *spanishBuilder) approach(previous string, first, start, onset int) {
	if first > 0 {
		b.coda(previous, start, onset, false)
	} else if previous != "" {
		b.transition(previous, onset)
	}
}

func spanishCodaSymbols(consonant, next string) []string {
	if strings.Contains("nŋ", consonant) && next != "" && strings.Contains("pbβmf", next) {
		return []string{"m", "n"}
	}
	return spanishSymbols[consonant]
}

func (b *spanishBuilder) transition(vowel string, consonant int) {
	spellings := spanishSpellings([]string{b.phones[consonant].Symbol}, "")
	b.addAvailable(consonant-1, consonant, consonant, append(prefixed(vowel+" ", spellings), prefixed(vowel, spellings)...)...)
}

func (b *spanishBuilder) coda(vowel string, start, end int, phraseEnd bool) {
	for i := start; i < end; {
		symbol, next := b.phones[i].Symbol, ""
		if i+1 < len(b.phones) {
			next = b.phones[i+1].Symbol
		}
		if i+1 < end {
			spellings := spanishClusters[symbol+next]
			if spellings == nil {
				spellings = spanishSpellings([]string{symbol, next}, "")
			}
			if i == start && vowel != "" && b.addAvailable(i-1, i, i+1, append(prefixed(vowel+" ", spellings), prefixed(vowel, spellings)...)...) {
				i += 2
				continue
			}
		}
		spellings := spanishCodaSymbols(symbol, next)
		last := phraseEnd && i+1 == end
		placed := false
		if i == start && vowel != "" {
			names := append(prefixed(vowel+" ", spellings), prefixed(vowel, spellings)...)
			placed = last && b.addAvailable(i-1, i, i, suffixed(names, "-")...) || b.addAvailable(i-1, i, i, names...)
		}
		if !placed {
			b.addAvailable(i, i, i, append(spellings, suffixed(spellings, "-")...)...)
		}
		if last {
			b.release(i, spellings...)
		}
		i++
	}
}
