package notation

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/yh2237/UtauTTS/internal/phonetics"
)

type Unit struct {
	Aliases    []string
	Sounds     []string
	Context    int
	Boundary   int
	Start, End bool
	Medial     bool
	Penalty    float64
}

type reading struct {
	sounds  []string
	penalty float64
}

type Notation struct {
	symbols    map[string][]reading
	starts     []string
	ends       []string
	separators string
	syllables  bool
	glideOnset bool
	trimDigits bool
	spaced     bool
	normalize  func(string) string
	restarted  []string
}

const (
	longestSymbol = 9
	medialPrefix  = "* "
)

type symbol struct {
	readings []reading
	token    int
}

func (n *Notation) Parse(alias string) []Unit {
	name := strings.TrimSpace(alias)
	if n.normalize != nil {
		name = n.normalize(name)
	}
	unit := Unit{Aliases: []string{alias}}
	for _, prefix := range n.starts {
		if rest, ok := strings.CutPrefix(name, prefix); ok && rest != "" {
			name, unit.Start = rest, true
			break
		}
	}
	if rest, ok := strings.CutPrefix(name, medialPrefix); ok && rest != "" {
		name, unit.Medial = rest, true
	}
	if !unit.Start && !unit.Medial {
		for _, prefix := range n.restarted {
			if rest, ok := strings.CutPrefix(name, prefix); ok && rest != "" {
				name, unit.Penalty = rest, .05
				break
			}
		}
	}
	for _, suffix := range n.ends {
		if rest, ok := strings.CutSuffix(name, suffix); ok && rest != "" {
			name, unit.End = rest, true
			break
		}
	}
	var symbols []symbol
	tokens := strings.FieldsFunc(name, func(r rune) bool { return strings.ContainsRune(n.separators, r) })
	for index, token := range tokens {
		if n.trimDigits && len(token) > 1 {
			if base := strings.TrimRight(token, "0123456789"); base != token && base != "" {
				return nil
			}
		}
		split := n.split(token)
		if split == nil {
			return nil
		}
		for _, readings := range split {
			symbols = append(symbols, symbol{readings, index})
		}
	}
	if len(symbols) == 0 {
		return nil
	}
	units := slices.DeleteFunc(n.expand(unit, symbols, len(tokens)), hasSyllables)
	if n.syllables && len(tokens) == 1 {
		romaji := name[0] < utf8.RuneSelf
		units = slices.DeleteFunc(units, func(unit Unit) bool {
			vowel := slices.IndexFunc(unit.Sounds, phonetics.IsVowel)
			if vowel < 0 {
				return unit.Sounds[0] != "ɴ"
			}
			return romaji && vowel != len(unit.Sounds)-1
		})
	}
	return units
}

func hasSyllables(unit Unit) bool {
	vowel, closed := false, false
	for _, sound := range unit.Sounds[unit.Context:] {
		if !phonetics.IsVowel(sound) {
			closed = vowel
		} else if closed {
			return true
		} else {
			vowel = true
		}
	}
	return false
}

func (n *Notation) split(token string) [][]reading {
	if token == "" {
		return [][]reading{}
	}
	if n.spaced && n.symbols[token] == nil {
		return nil
	}
	for size := min(len(token), longestSymbol); size > 0; size-- {
		if readings := n.symbols[token[:size]]; readings != nil {
			if rest := n.split(token[size:]); rest != nil {
				return append([][]reading{readings}, rest...)
			}
		}
	}
	return nil
}

func (n *Notation) expand(base Unit, symbols []symbol, tokens int) []Unit {
	units := []Unit{base}
	starts := [][]int{nil}
	for _, s := range symbols {
		var next []Unit
		var nextStarts [][]int
		for i, unit := range units {
			for _, r := range s.readings {
				grown := unit
				grown.Sounds = append(slices.Clone(unit.Sounds), r.sounds...)
				grown.Penalty += r.penalty
				next = append(next, grown)
				nextStarts = append(nextStarts, append(slices.Clone(starts[i]), len(unit.Sounds)))
			}
		}
		units, starts = next, nextStarts
	}
	for i := range units {
		n.locate(&units[i], symbols, starts[i], tokens)
	}
	return units
}

func (n *Notation) locate(unit *Unit, symbols []symbol, starts []int, tokens int) {
	count := len(unit.Sounds)
	at := func(index int) int {
		if index < len(starts) {
			return starts[index]
		}
		return count
	}
	first := 0
	if tokens > 1 {
		for first < len(symbols) && symbols[first].token < tokens-1 {
			first++
		}
	} else if len(symbols) > 1 && phonetics.IsVowel(unit.Sounds[0]) {
		first = 1
	}
	unit.Context = at(first)
	content := unit.Sounds[unit.Context:]
	vowel := slices.IndexFunc(content, phonetics.IsVowel)
	if vowel < 0 {
		unit.Boundary = unit.Context
		if tokens == 1 && unit.Context > 0 && len(content) > 1 {
			unit.Boundary++
		} else if unit.Context == 0 {
			unit.Boundary = count - 1
		}
		return
	}
	if n.glideOnset {
		vowel = slices.IndexFunc(content, func(s string) bool { return phonetics.IsVowel(s) || phonetics.IsGlide(s) })
		if vowel == 0 && len(content) > 1 && phonetics.IsGlide(content[0]) {
			vowel = 1
		}
	}
	unit.Boundary = unit.Context + vowel
	if unit.End && len(symbols) == 1 && phonetics.IsVowel(unit.Sounds[0]) {
		unit.Context, unit.Boundary = count, count
	}
}

const otherPenalty = .25

func (n *Notation) Inventory(aliases, others []string) []Unit {
	var units []Unit
	index := map[string]int{}
	for i, alias := range slices.Concat(aliases, others) {
		for _, unit := range n.Parse(alias) {
			if i >= len(aliases) {
				unit.Penalty += otherPenalty
			}
			key := strings.Join(unit.Sounds, " ") + "|" + string(rune('0'+unit.Context)) + string(rune('0'+unit.Boundary))
			if unit.Start {
				key += "^"
			}
			if unit.End {
				key += "$"
			}
			if unit.Medial {
				key += "*"
			}
			if at, ok := index[key]; ok {
				if i >= len(aliases) {
					continue
				}
				units[at].Penalty = min(units[at].Penalty, unit.Penalty)
				if !slices.Contains(units[at].Aliases, alias) {
					units[at].Aliases = append(units[at].Aliases, alias)
				}
				continue
			}
			index[key] = len(units)
			units = append(units, unit)
		}
	}
	return units
}
