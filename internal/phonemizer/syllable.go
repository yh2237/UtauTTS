package phonemizer

import (
	"fmt"
	"slices"
	"strings"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

type syllablePhonemizer struct {
	id, language string
	spelling     *syllableSpelling
}

func (p syllablePhonemizer) ID() string       { return p.id }
func (p syllablePhonemizer) Language() string { return p.language }

type syllableSpelling struct {
	consonants, vowels map[string][]string
	front, prevocalic  map[string][]string
	clusters           map[string][]string
	joints             []string
	starts, endings    []string
	labialNasals       []string
	pairs              bool
}

const syllableGlideShare = 0.35

func (s *syllableSpelling) spellings(consonants []string, vowel string) []string {
	result := []string{""}
	for i, consonant := range consonants {
		symbols := s.consonants[consonant]
		next := vowel
		if i+1 < len(consonants) {
			next = consonants[i+1]
		}
		if front := s.front[consonant]; front != nil && (next == "e" || next == "i" || next == "j") {
			symbols = front
		} else if before := s.prevocalic[consonant]; before != nil && vowel != "" {
			symbols = before
		}
		var spellings []string
		for _, left := range result {
			for _, symbol := range symbols {
				spellings = append(spellings, left+symbol)
			}
		}
		result = spellings
	}
	if vowel == "" {
		return result
	}
	var syllables []string
	for _, joint := range s.joints {
		for _, spelling := range s.vowels[vowel] {
			syllables = append(syllables, suffixed(result, joint+spelling)...)
		}
	}
	return syllables
}

func (p syllablePhonemizer) Aliases(utterance linguistics.Utterance, config voicebank.AliasConfig) ([]voicebank.AliasHints, error) {
	morae := utterance.Morae
	hints := make([]voicebank.AliasHints, len(morae))
	for start := 0; start < len(morae); {
		if morae[start].Pause {
			start++
			continue
		}
		end := start
		b := syllableBuilder{syllableSpelling: p.spelling, has: config.Has}
		for ; end < len(morae) && !morae[end].Pause; end++ {
			for _, phone := range morae[end].Phones {
				if p.spelling.consonants[phone.Symbol] == nil && p.spelling.vowels[phone.Symbol] == nil {
					return nil, fmt.Errorf("unsupported %s phoneme %q", p.language, phone.Symbol)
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

type syllableBuilder struct {
	*syllableSpelling
	has    func(string) bool
	phones []linguistics.Phone
	pieces []aliasPiece
}

func (b *syllableBuilder) available(names []string) bool {
	return b.has != nil && slices.ContainsFunc(names, b.has)
}

func (b *syllableBuilder) add(first, boundary, last int, names ...string) {
	b.pieces = append(b.pieces, aliasPiece{names: uniqueStrings(names), first: first, boundary: boundary, last: last})
}

func (b *syllableBuilder) addAvailable(first, boundary, last int, names ...string) bool {
	if !b.available(names) {
		return false
	}
	b.add(first, boundary, last, names...)
	return true
}

func (b *syllableBuilder) build() {
	previous := ""
	for i := 0; i < len(b.phones); {
		run := i
		for run < len(b.phones) && b.phones[run].Role != "nucleus" && !(b.phones[run].Role == "coda" && b.vowels[b.phones[run].Symbol] != nil) {
			run++
		}
		if run == len(b.phones) {
			b.coda(previous, i, run, true)
			return
		}
		vowel := b.phones[run].Symbol
		if run == i {
			b.vowel(previous, vowel, i)
		} else if velar := run - 1; b.phones[velar].Symbol == "ŋ" && b.phones[velar].Role == "coda" {
			b.coda(previous, i, run, false)
			b.vowel("ŋ", vowel, run)
		} else {
			b.syllable(previous, vowel, i, run)
		}
		previous = vowel
		i = run + 1
	}
	last := len(b.phones) - 1
	b.release(last, b.vowels[previous]...)
}

func (b *syllableBuilder) release(last int, spellings ...string) {
	var names []string
	for _, ending := range b.endings {
		names = append(names, suffixed(spellings, ending)...)
	}
	if b.addAvailable(last, last+1, last, names...) {
		b.pieces[len(b.pieces)-1].release = true
	}
}

func (b *syllableBuilder) vowel(previous, vowel string, at int) {
	names := b.vowels[vowel]
	if previous == "" {
		b.add(at, at, at, append(b.starting(names), names...)...)
	} else if !b.addAvailable(at-1, at, at, b.linked(previous, names)...) {
		b.add(at, at, at, append(names[:len(names):len(names)], prefixed("- ", names)...)...)
	}
}

func (b *syllableBuilder) syllable(previous, vowel string, start, nucleus int) {
	symbols := make([]string, nucleus-start)
	linking := len(symbols) - 1
	for i := range symbols {
		symbols[i] = b.phones[start+i].Symbol
		if b.phones[start+i].Role == "onset" {
			linking = min(linking, i)
		}
	}
	for first := linking; first < len(symbols); first++ {
		names := b.spellings(symbols[first:], vowel)
		onset := start + first
		glide := symbols[len(symbols)-1]
		glided := b.vowels[glide] != nil
		if glided && first+1 == len(symbols) && first > linking {
			b.syllable(previous, glide, start, nucleus-1)
			b.vowel(glide, vowel, nucleus)
			return
		}
		if first == 0 && previous == "" && b.addAvailable(onset, nucleus, nucleus, append(b.starting(names), names...)...) {
			return
		}
		if first == 0 && previous != "" && b.addAvailable(onset-1, nucleus, nucleus, b.linked(previous, names)...) {
			return
		}
		if first > 0 {
			var linked []string
			for _, left := range b.codaSymbols(symbols[first-1], symbols[first]) {
				linked = append(linked, prefixed(left+" ", names)...)
			}
			if b.available(linked) {
				b.coda(previous, start, onset, false)
				b.add(onset-1, nucleus, nucleus, linked...)
				return
			}
		}
		palatal := map[string]string{"i": "j", "j": "j", "u": "w", "w": "w"}[vowel]
		single := first+1 == len(symbols) && !glided
		if !b.available(names) && single && palatal != "" {
			var rising []string
			for _, next := range "eaou" {
				rising = append(rising, b.spellings([]string{symbols[first], palatal}, string(next))...)
			}
			if b.available(rising) {
				b.approach(previous, first, start, onset)
				b.add(onset, nucleus, nucleus, rising...)
				b.add(nucleus, nucleus, nucleus, append(b.vowels[vowel][:1:1], prefixed("- ", b.vowels[vowel])...)...)
				b.pieces[len(b.pieces)-1].part = syllableGlideShare
				return
			}
		}
		if b.available(names) || first+1 == len(symbols) {
			b.approach(previous, first, start, onset)
			b.add(onset, nucleus, nucleus, append(names[:len(names):len(names)], b.starting(names)...)...)
			return
		}
	}
}

func (b *syllableBuilder) approach(previous string, first, start, onset int) {
	if first > 0 {
		b.coda(previous, start, onset, false)
	} else if previous != "" {
		b.transition(previous, onset)
	}
}

func (b *syllableBuilder) codaSymbols(consonant, next string) []string {
	if b.labialNasals != nil && strings.Contains("nŋ", consonant) && next != "" && strings.Contains("pbβmf", next) {
		return b.labialNasals
	}
	return b.consonants[consonant]
}

func (b *syllableBuilder) starting(names []string) []string {
	var result []string
	for _, start := range b.starts {
		result = append(result, prefixed(start, names)...)
	}
	return result
}

func (b *syllableBuilder) linked(previous string, names []string) []string {
	var result []string
	for _, separator := range []string{" ", ""} {
		left := b.vowels[previous]
		if left == nil {
			left = b.consonants[previous]
		}
		for _, symbol := range left {
			result = append(result, prefixed(symbol+separator, names)...)
		}
	}
	return result
}

func (b *syllableBuilder) transition(vowel string, consonant int) {
	b.addAvailable(consonant-1, consonant, consonant, b.linked(vowel, b.spellings([]string{b.phones[consonant].Symbol}, ""))...)
}

func (b *syllableBuilder) coda(vowel string, start, end int, phraseEnd bool) {
	for i := start; i < end; {
		symbol, next := b.phones[i].Symbol, ""
		if i+1 < len(b.phones) {
			next = b.phones[i+1].Symbol
		}
		if i+1 < end {
			spellings := b.clusters[symbol+next]
			if spellings == nil {
				spellings = b.spellings([]string{symbol, next}, "")
			}
			if i == start && vowel != "" && b.addAvailable(i-1, i, i+1, b.linked(vowel, spellings)...) {
				i += 2
				continue
			}
		}
		spellings := b.codaSymbols(symbol, next)
		last := phraseEnd && i+1 == end
		placed := false
		if i == start && vowel != "" {
			names := b.linked(vowel, spellings)
			placed = last && b.addAvailable(i-1, i, i, suffixed(names, "-")...) || b.addAvailable(i-1, i, i, names...)
		}
		if !placed {
			b.addAvailable(i, i, i, append(spellings, suffixed(spellings, "-")...)...)
		}
		if last {
			b.release(i, spellings...)
		} else if b.pairs && next != "" && b.vowels[next] == nil {
			var pairs []string
			for _, left := range spellings {
				pairs = append(pairs, prefixed(left+" ", b.consonants[next])...)
			}
			b.addAvailable(i, i+1, i+1, pairs...)
		}
		i++
	}
}
