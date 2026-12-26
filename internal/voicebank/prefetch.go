package voicebank

import (
	"slices"
	"sort"

	"github.com/yh2237/UtauTTS/internal/linguistics"
)

// 先読み用の候補を返す。WAVの検証と原音選択は合成時に行う。
func (b *Bank) CandidateSourcePaths(morae []linguistics.Mora, cfg ResolveConfig) []string {
	policy := cfg.AliasPolicy
	if policy == "" {
		policy = AliasPolicyAuto
	}
	affix, _, hasAffix := b.AffixForToneAndColor(cfg.Tone, cfg.Color)
	paths := make(map[string]bool)
	collect := func(specs []aliasCandidate) {
		if hasAffix {
			specs = affixCandidatesWithFallback(specs, affix, true)
		}
		for _, spec := range specs {
			for _, entry := range b.Entries[spec.name] {
				if entry.Filename != "" {
					paths[entry.Filename] = true
				}
			}
		}
	}
	previous, initial := "", true
	for position, mora := range morae {
		if mora.Pause {
			previous, initial = "", true
			continue
		}
		aliases := aliasesAt(cfg.Aliases, position)
		if aliases != nil && len(aliases.Main) > 0 {
			collect(explicitMainAliasCandidates(aliases.Main, aliases.MainKinds, nil, mora.Text))
			collect(explicitAliasCandidates(aliases.Transition, nil, AliasVC))
		} else {
			collect(aliasCandidatesWithPolicy(mora.Text, previous, initial, policy))
			if previous == "cl" {
				collect(aliasCandidatesWithPolicy(mora.Text, "", true, policy))
			}
			consonant := mora.Consonant
			if consonant == "" {
				consonant = linguistics.ConsonantOf(mora.Text)
			}
			collect(vcAliasCandidates(previous, consonant, policy))
		}
		if aliases != nil {
			for _, names := range slices.Concat(aliases.Onsets, aliases.Endings) {
				collect(explicitAliasCandidates(names, nil, AliasOther))
			}
		}
		previous, initial = mora.Vowel, false
	}
	result := make([]string, 0, len(paths))
	for path := range paths {
		result = append(result, path)
	}
	sort.Strings(result)
	return result
}
