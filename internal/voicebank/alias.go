package voicebank

import (
	"fmt"
	"strings"
	"unicode"
)

type AliasKind string

const (
	AliasCV    AliasKind = "CV"
	AliasVCV   AliasKind = "VCV"
	AliasVC    AliasKind = "VC"
	AliasOther AliasKind = "other"
)

type AliasPolicy string

const (
	AliasPolicyAuto       AliasPolicy = "auto"
	AliasPolicyEnhanced   AliasPolicy = "cvvc-enhanced"
	AliasPolicyVCVPrefer  AliasPolicy = "vcv-prefer"
	AliasPolicyCVVCPrefer AliasPolicy = "cvvc-prefer"
	AliasPolicyCVOnly     AliasPolicy = "cv-only"
)

func (p AliasPolicy) valid() bool {
	return p == "" || p == AliasPolicyAuto || p == AliasPolicyEnhanced || p == AliasPolicyVCVPrefer || p == AliasPolicyCVVCPrefer || p == AliasPolicyCVOnly
}

func (p AliasPolicy) resolved() (AliasPolicy, error) {
	if p == "" {
		p = AliasPolicyAuto
	}
	if !p.valid() {
		return "", fmt.Errorf("unknown alias policy %q", p)
	}
	return p, nil
}

type AliasCapabilities struct {
	Counts         map[AliasKind]int
	VCVContexts    map[string]int
	VCContexts     map[string]int
	InitialAliases int
	ContextVCV     int
	HasVCV         bool
	HasVC          bool
	HasInitialVCV  bool
	HasNContextVCV bool
}

func ClassifyAlias(alias string) AliasKind {
	alias = strings.TrimSpace(alias)
	if base, _, ok := splitToneSuffix(alias); ok {
		alias = base
	}
	if alias == "" {
		return AliasOther
	}
	parts := strings.Fields(alias)
	if len(parts) == 1 {
		if containsKana(parts[0]) {
			return AliasCV
		}
		return AliasOther
	}
	if len(parts) != 2 {
		return AliasOther
	}
	if parts[0] == "*" && containsKana(parts[1]) {
		return AliasCV
	}
	if (parts[0] == "-" || isVowelContext(parts[0])) && containsKana(parts[1]) {
		return AliasVCV
	}
	if (containsKana(parts[0]) || isVowelContext(parts[0])) && isConsonantContext(parts[1]) {
		return AliasVC
	}
	return AliasOther
}

func containsKana(value string) bool {
	for _, r := range value {
		if unicode.In(r, unicode.Hiragana, unicode.Katakana) {
			return true
		}
	}
	return false
}

// 語頭形式は先行母音を持たないため、実VCV数には含めない。
func IsInitialContextAlias(alias string) bool {
	parts := strings.Fields(strings.TrimSpace(alias))
	return len(parts) >= 2 && parts[0] == "-" && containsKana(parts[1])
}

func IsContextVCVAlias(alias string) bool {
	parts := strings.Fields(strings.TrimSpace(alias))
	return len(parts) >= 2 && isVowelContext(parts[0]) && containsKana(parts[1])
}

// 語頭の「- CV」は先行母音を持たないため、単独音として扱う。
func IsSingleCVSelection(selection Selection) bool {
	kind := selection.Kind
	if kind == "" {
		kind = ClassifyAlias(selection.Alias)
	}
	if selection.Composite || selection.Transition != nil || len(selection.Endings) > 0 {
		return false
	}
	if kind == AliasCV {
		return true
	}
	return (kind == AliasVCV || kind == AliasOther) && IsInitialContextAlias(selection.Alias)
}

func IsSingleCVSelections(selections []Selection) bool {
	seen := false
	for _, selection := range selections {
		if selection.Mora.Pause || isSyntheticClosure(selection) {
			continue
		}
		seen = true
		if !IsSingleCVSelection(selection) {
			return false
		}
	}
	return seen
}

func isSyntheticClosure(selection Selection) bool {
	return selection.Alias == "<closure>" && selection.Kind == AliasOther && selection.Entry.Filename == ""
}

func isVowelContext(value string) bool {
	value = strings.ToLower(value)
	switch value {
	case "a", "i", "u", "e", "o", "n", "あ", "い", "う", "え", "お", "ん", "ア", "イ", "ウ", "エ", "オ", "ン":
		return true
	default:
		return false
	}
}

func isConsonantContext(value string) bool {
	if len(value) == 0 || len(value) > 4 {
		return false
	}
	for _, r := range value {
		isLetter := (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z')
		if !isLetter || strings.ContainsRune("aeiouAEIOU", r) {
			return false
		}
	}
	return true
}

func (b *Bank) RecommendCVVCEnhanced() bool {
	capabilities := b.aliasCapabilitiesCached()
	vc := capabilities.Counts[AliasVC]
	vcv := capabilities.ContextVCV
	return vc >= 24 && (vcv == 0 || vc*2 >= vcv)
}

func (b *Bank) AliasCapabilities() AliasCapabilities {
	return cloneAliasCapabilities(b.aliasCapabilitiesCached())
}

func cloneAliasCapabilities(src AliasCapabilities) AliasCapabilities {
	dst := src
	dst.Counts = make(map[AliasKind]int, len(src.Counts))
	for k, v := range src.Counts {
		dst.Counts[k] = v
	}
	dst.VCVContexts = make(map[string]int, len(src.VCVContexts))
	for k, v := range src.VCVContexts {
		dst.VCVContexts[k] = v
	}
	dst.VCContexts = make(map[string]int, len(src.VCContexts))
	for k, v := range src.VCContexts {
		dst.VCContexts[k] = v
	}
	return dst
}

func (b *Bank) aliasCapabilitiesCached() AliasCapabilities {
	if b == nil {
		return AliasCapabilities{
			Counts:      map[AliasKind]int{},
			VCVContexts: map[string]int{},
			VCContexts:  map[string]int{},
		}
	}
	counts := [3]int{len(b.Entries), len(b.Subbanks), len(b.PrefixMap)}
	b.capabilitiesMu.Lock()
	if b.cachedCapabilitiesReady && b.cachedCapabilitiesCounts == counts {
		cached := b.cachedCapabilities
		b.capabilitiesMu.Unlock()
		return cached
	}
	b.capabilitiesMu.Unlock()

	capabilities := AliasCapabilities{
		Counts:      map[AliasKind]int{},
		VCVContexts: map[string]int{},
		VCContexts:  map[string]int{},
	}
	for rawAlias := range b.Entries {
		alias := b.aliasForInventory(rawAlias)
		kind := ClassifyAlias(alias)
		if kind == AliasOther && (IsInitialContextAlias(alias) || IsContextVCVAlias(alias)) {
			kind = AliasVCV
		}
		capabilities.Counts[kind]++
		parts := strings.Fields(alias)
		if len(parts) != 2 {
			if IsInitialContextAlias(alias) || IsContextVCVAlias(alias) {
				parts = parts[:2]
			} else {
				continue
			}
		}
		switch {
		case IsInitialContextAlias(alias):
			capabilities.HasVCV = true
			capabilities.VCVContexts[parts[0]]++
			capabilities.InitialAliases++
			capabilities.HasInitialVCV = true
			if parts[0] == "n" {
				capabilities.HasNContextVCV = true
			}
		case IsContextVCVAlias(alias):
			capabilities.HasVCV = true
			capabilities.VCVContexts[parts[0]]++
			capabilities.ContextVCV++
			if parts[0] == "n" {
				capabilities.HasNContextVCV = true
			}
		case kind == AliasVC:
			capabilities.HasVC = true
			capabilities.VCContexts[parts[0]]++
		}
	}
	b.capabilitiesMu.Lock()
	b.cachedCapabilities = capabilities
	b.cachedCapabilitiesCounts = counts
	b.cachedCapabilitiesReady = true
	b.capabilitiesMu.Unlock()
	return capabilities
}

func (b *Bank) aliasForInventory(alias string) string {
	alias = strings.TrimSpace(alias)
	if base, _, ok := splitToneSuffix(alias); ok {
		alias = base
	}
	var bestPrefix, bestSuffix string
	consider := func(prefix, suffix string) {
		if prefix != "" && len(prefix) > len(bestPrefix) && strings.HasPrefix(alias, prefix) && len(alias) > len(prefix) {
			bestPrefix = prefix
		}
		if suffix != "" && len(suffix) > len(bestSuffix) && strings.HasSuffix(alias, suffix) && len(alias) > len(suffix) {
			bestSuffix = suffix
		}
	}
	if b != nil {
		for _, subbank := range b.Subbanks {
			consider(subbank.Prefix, subbank.Suffix)
		}
		for _, affix := range b.PrefixMap {
			consider(affix.Prefix, affix.Suffix)
		}
	}
	if bestSuffix != "" {
		alias = strings.TrimSuffix(alias, bestSuffix)
	}
	if bestPrefix != "" {
		alias = strings.TrimPrefix(alias, bestPrefix)
	}
	alias = strings.TrimSpace(alias)
	if base, _, ok := splitToneSuffix(alias); ok {
		alias = base
	}
	return alias
}
