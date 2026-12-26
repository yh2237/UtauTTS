package voicebank

import (
	"maps"
	"os"
	"slices"
	"strings"

	presampfile "github.com/yh2237/utauio/presamp"
)

type Presamp struct {
	Path         string
	Vowels       map[string]string
	Consonants   map[string]string
	Replacements map[string]string
	Endings      []string
}

func (b *Bank) AliasConfig(tone, color string) AliasConfig {
	config := AliasConfig{Has: func(alias string) bool { return b.hasAlias(alias, tone, color) }}
	config.Inventory = func() (string, []string, []string) {
		_, phonemizer := b.SuggestedLanguage()
		aliases, others := b.aliasNames(tone, color)
		return phonemizer, aliases, others
	}
	if p := b.Presamp; p != nil {
		config.Vowels, config.Consonants, config.Replacements, config.Endings = p.Vowels, p.Consonants, p.Replacements, p.Endings
	}
	return config
}

func (b *Bank) hasAlias(alias, tone, color string) bool {
	if len(b.Entries[alias]) > 0 {
		return true
	}
	affix, _, ok := b.AffixForToneAndColor(tone, color)
	return ok && len(b.Entries[affix.Prefix+alias+affix.Suffix]) > 0
}

func (b *Bank) aliasNames(tone, color string) (aliases, others []string) {
	affix, _, _ := b.AffixForToneAndColor(tone, color)
	for _, alias := range slices.Sorted(maps.Keys(b.Entries)) {
		base, prefixed := strings.CutPrefix(alias, affix.Prefix)
		base, suffixed := strings.CutSuffix(base, affix.Suffix)
		if prefixed && suffixed && base != "" {
			aliases = append(aliases, base)
		} else {
			others = append(others, alias)
		}
	}
	return aliases, others
}

func (b *Bank) loadPresamp(rootEntries ...[]os.DirEntry) {
	path := findRootFile(b.Root, "presamp.ini", rootEntries...)
	if path == "" {
		return
	}
	text, err := readMetadata(path)
	if err != nil {
		b.Diagnostics = append(b.Diagnostics, Diagnostic{Path: path, Message: err.Error()})
		return
	}
	config := presampfile.Parse(text)
	b.Presamp = &Presamp{Path: path, Vowels: config.Vowels, Consonants: config.Consonants,
		Replacements: config.Replacements, Endings: config.Endings}
}
