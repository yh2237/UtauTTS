package voicebank

import (
	"strings"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/oto"
)

func (c candidateContext) positionCandidates(position int, mora linguistics.Mora, aliases *AliasHints, previousVowel string, phraseStart bool) ([]Selection, *MissingAliasError) {
	b, policy, affix, hasAffix := c.bank, c.policy, c.affix, c.hasAffix
	candidateSpecs := aliasCandidatesWithPolicy(mora.Text, previousVowel, phraseStart, policy)
	consonant := mora.Consonant
	if consonant == "" {
		consonant = linguistics.ConsonantOf(mora.Text)
	}
	transitionSpecs := vcAliasCandidates(previousVowel, consonant, policy)
	explicitCandidates := aliases != nil && len(aliases.Main) > 0
	if explicitCandidates {
		candidateSpecs = explicitMainAliasCandidates(aliases.Main, aliases.MainKinds, aliases.MainSpans, mora.Text)
		transitionSpecs = explicitAliasCandidates(aliases.Transition, aliases.TransitionSpans, AliasVC)
		if policy == AliasPolicyCVOnly {
			transitionSpecs = nil
		}
	}
	var onsetSpecs, endingSpecs [][]aliasCandidate
	if aliases != nil {
		for index, onsetAliases := range aliases.Onsets {
			onsetSpecs = append(onsetSpecs, explicitAliasCandidates(onsetAliases, aliases.OnsetSpans[index], AliasOther))
		}
		for index, endingAliases := range aliases.Endings {
			var spans []PhoneSpan
			if index < len(aliases.EndingSpans) {
				spans = aliases.EndingSpans[index]
			}
			endingSpecs = append(endingSpecs, explicitAliasCandidates(endingAliases, spans, AliasOther))
		}
	}
	if hasAffix {
		strictSubbank := c.subbank.ID != "" && c.subbank.ID != "prefix.map"
		if strictSubbank {
			affixedCandidates := affixCandidatesWithFallback(candidateSpecs, affix, false)
			affixedTransitions := affixCandidatesWithFallback(transitionSpecs, affix, false)
			if c.hasUsableCandidateEntries(affixedCandidates) {
				candidateSpecs = affixedCandidates
			} else {
				// 専用oto配下に接辞なしaliasを置くOpenUtau音源へフォールバックする。
				candidateSpecs = affixCandidatesWithFallback(candidateSpecs, affix, true)
			}
			if c.hasUsableCandidateEntries(affixedTransitions) {
				transitionSpecs = affixedTransitions
			} else {
				transitionSpecs = affixCandidatesWithFallback(transitionSpecs, affix, true)
			}
		} else {
			candidateSpecs = affixCandidatesWithFallback(candidateSpecs, affix, true)
			transitionSpecs = affixCandidatesWithFallback(transitionSpecs, affix, true)
		}
		for index := range onsetSpecs {
			onsetSpecs[index] = affixCandidatesWithFallback(onsetSpecs[index], affix, true)
		}
		for index := range endingSpecs {
			endingSpecs[index] = affixCandidatesWithFallback(endingSpecs[index], affix, true)
		}
	}
	if explicitCandidates && aliases.MainFirstAvailable {
		candidateSpecs = c.firstUsable(candidateSpecs)
		transitionSpecs = c.firstUsable(transitionSpecs)
	}
	if !explicitCandidates && previousVowel == "cl" && !c.hasUsableCandidateEntries(candidateSpecs) {
		// 促音後は無音から始まるため、単独音がなければ語頭形を使う。
		headSpecs := aliasCandidatesWithPolicy(mora.Text, "", true, policy)
		if hasAffix {
			headSpecs = affixCandidatesWithFallback(headSpecs, affix, true)
		}
		candidateSpecs = headSpecs
	}
	if !explicitCandidates {
		candidateSpecs = c.preferOriginalKanaCandidates(candidateSpecs)
	}
	endingPhones := make([][]string, len(endingSpecs))
	for i := range endingSpecs {
		if aliases != nil && i < len(aliases.EndingPhones) {
			endingPhones[i] = aliases.EndingPhones[i]
		}
	}
	allSpecs := append(append([]aliasCandidate{}, candidateSpecs...), transitionSpecs...)
	for _, specs := range endingSpecs {
		allSpecs = append(allSpecs, specs...)
	}
	builder := &positionBuilder{
		context: c, position: position, mora: mora, candidates: candidateNames(allSpecs),
		onsetSpecs: onsetSpecs, endingSpecs: endingSpecs, endingPhones: endingPhones,
	}
	var candidatesAtPosition []Selection
	for _, candidate := range candidateSpecs {
		for _, validated := range builder.validatedEntries(candidate.name, b.Entries[candidate.name]) {
			main := builder.attachVariants(builder.selection(candidate, AliasKind(candidate.kind), validated))
			if !explicitCandidates {
				candidatesAtPosition = append(candidatesAtPosition, main)
			}
			if candidate.kind != AliasCV || isWildcardAlias(candidate.name) || len(transitionSpecs) == 0 {
				if explicitCandidates {
					candidatesAtPosition = append(candidatesAtPosition, main)
				}
				continue
			}
			compositeAdded := false
			for _, transitionSpec := range transitionSpecs {
				for _, validatedTransition := range builder.validatedEntries(transitionSpec.name, b.Entries[transitionSpec.name]) {
					transition := builder.selection(transitionSpec, AliasVC, validatedTransition)
					composite := main
					composite.Composite = true
					composite.Transition = &transition
					composite.TransitionBeforeNote = aliases != nil && aliases.TransitionBeforeNote
					composite.TransitionScore = transition.TargetScore
					candidatesAtPosition = append(candidatesAtPosition, composite)
					compositeAdded = true
				}
			}
			if explicitCandidates && !compositeAdded {
				candidatesAtPosition = append(candidatesAtPosition, main)
			}
		}
	}
	if len(candidatesAtPosition) == 0 && !explicitCandidates {
		candidatesAtPosition = builder.sameVowelContinuations(previousVowel)
	}
	rejections := builder.rejections
	for index := range candidatesAtPosition {
		selected := &candidatesAtPosition[index]
		selected.CandidateRejections = append([]CandidateRejection(nil), rejections...)
		if selected.Transition != nil {
			selected.Transition.CandidateRejections = append([]CandidateRejection(nil), rejections...)
		}
		for endingIndex := range selected.Endings {
			selected.Endings[endingIndex].CandidateRejections = append([]CandidateRejection(nil), rejections...)
		}
	}
	if len(candidatesAtPosition) == 0 {
		if mora.Vowel == "cl" {
			return []Selection{{
				Position: position, Mora: mora, Alias: "<closure>",
				Kind: AliasOther, FallbackTier: 0,
				CandidateCount: 1,
				TargetScore:    100,
			}}, nil
		}
		return nil, &MissingAliasError{Position: position, Mora: mora.Text, Candidates: builder.candidates, CandidateRejections: rejections}
	}
	applyCompositePreferences(candidatesAtPosition, policy)
	candidatesAtPosition = pruneCandidates(candidatesAtPosition)
	for index := range candidatesAtPosition {
		candidatesAtPosition[index].CandidateCount = len(candidatesAtPosition)
		if candidatesAtPosition[index].Transition != nil {
			candidatesAtPosition[index].Transition.CandidateCount = len(candidatesAtPosition)
		}
		for endingIndex := range candidatesAtPosition[index].Endings {
			candidatesAtPosition[index].Endings[endingIndex].CandidateCount = len(candidatesAtPosition)
		}
	}
	return candidatesAtPosition, nil
}

type validatedEntry struct {
	entry      oto.Entry
	validation EntryValidation
}

type positionBuilder struct {
	context      candidateContext
	position     int
	mora         linguistics.Mora
	candidates   []string
	onsetSpecs   [][]aliasCandidate
	endingSpecs  [][]aliasCandidate
	endingPhones [][]string
	rejections   []CandidateRejection
}

func (p *positionBuilder) validatedEntries(alias string, entries []oto.Entry) []validatedEntry {
	valid := make([]validatedEntry, 0, len(entries))
	for _, entry := range entries {
		validation := p.context.validateEntry(entry)
		if validation.Status == "unusable" {
			p.rejections = append(p.rejections, CandidateRejection{Alias: alias, Source: entry.Filename, Reason: validation.Reason})
			continue
		}
		valid = append(valid, validatedEntry{entry: entry, validation: validation})
	}
	return valid
}

func (p *positionBuilder) selection(spec aliasCandidate, kind AliasKind, validated validatedEntry) Selection {
	c := p.context
	return Selection{
		Position: p.position, Mora: p.mora, Alias: spec.name, Kind: kind, Span: spec.span,
		FallbackTier: spec.tier, Entry: validated.entry,
		TargetScore: validatedCandidateScore(spec.tier, validated.entry, validated.validation),
		SubbankID:   c.subbank.ID, Color: c.subbank.Color, RequestedTone: c.requestedTone,
		ResolvedTone: c.resolvedTone, EntryStatus: validated.validation.Status, EntryValidation: validated.validation.Checks,
	}
}

func (p *positionBuilder) attachVariants(main Selection) Selection {
	for _, specs := range p.onsetSpecs {
		if best, ok := p.bestSelection(specs); ok {
			main.Onsets = append(main.Onsets, best)
		}
	}
	for index, specs := range p.endingSpecs {
		if best, ok := p.bestSelection(specs); ok {
			best.CodaPhones = append([]string(nil), p.endingPhones[index]...)
			main.Endings = append(main.Endings, best)
		}
	}
	return main
}

func (p *positionBuilder) bestSelection(specs []aliasCandidate) (Selection, bool) {
	var best Selection
	found := false
	for _, spec := range specs {
		for _, validated := range p.validatedEntries(spec.name, p.context.bank.Entries[spec.name]) {
			if choice := p.selection(spec, AliasOther, validated); !found || choice.TargetScore > best.TargetScore {
				best, found = choice, true
			}
		}
	}
	return best, found
}

const (
	steadyVowelDelayMs   = 80  // 母音の始まりから安定部分までの時間
	steadyVowelLeadMs    = 60  // 安定部分より前から読む長さ。先行発声と固定範囲に使う
	steadyVowelOverlapMs = 40  // 直前の同じ母音と重ねる長さ
	steadyVowelMinMs     = 120 // 切り出した後に残す最短の長さ
)

// 同じ母音の連続音（a あ）も単独音もない音源では、同じ母音の別の原音から安定部分を切り出してつなぐ。
// 語頭形は無音から始まり、句中で途切れて聞こえるため使わない。
func (p *positionBuilder) sameVowelContinuations(previousVowel string) []Selection {
	c := p.context
	vowelKana := map[string]string{"a": "あ", "i": "い", "u": "う", "e": "え", "o": "お"}[previousVowel]
	if vowelKana == "" || p.mora.Vowel != previousVowel || (p.mora.Text != "ー" && p.mora.Text != vowelKana) {
		return nil
	}
	donors := aliasCandidatesWithPolicy(vowelKana, "", true, c.policy)
	for _, context := range []string{"a", "i", "u", "e", "o", "n"} {
		donors = append(donors, aliasCandidatesWithPolicy(vowelKana, context, false, c.policy)...)
	}
	name := previousVowel + " " + vowelKana
	if c.hasAffix {
		donors = affixCandidatesWithFallback(donors, c.affix, true)
		name = c.affix.Prefix + name + c.affix.Suffix
	}
	// 後段は別名から母音どうしのつなぎとして扱う。
	spec := aliasCandidate{name: name, tier: 2, kind: AliasVCV}
	var result []Selection
	for _, donor := range uniqueCandidates(donors) {
		for _, entry := range c.bank.Entries[donor.name] {
			derived, ok := steadyVowelEntry(entry, name)
			if !ok {
				continue
			}
			for _, validated := range p.validatedEntries(name, []oto.Entry{derived}) {
				result = append(result, p.attachVariants(p.selection(spec, AliasVCV, validated)))
			}
		}
	}
	return result
}

func steadyVowelEntry(entry oto.Entry, alias string) (oto.Entry, bool) {
	offset := entry.Offset + entry.Preutterance + steadyVowelDelayMs - steadyVowelLeadMs
	derived := entry
	derived.Alias = alias
	derived.Offset = offset
	derived.Fixed = steadyVowelLeadMs
	derived.Preutterance = steadyVowelLeadMs
	derived.Overlap = steadyVowelOverlapMs
	// 負の除外範囲はoffsetからの長さなので、元の終わりを保つように付け直す。
	if entry.Blank < 0 {
		end := entry.Offset - entry.Blank
		if end-offset < steadyVowelMinMs {
			return oto.Entry{}, false
		}
		derived.Blank = offset - end
	}
	return derived, true
}

func (c candidateContext) firstUsable(candidates []aliasCandidate) []aliasCandidate {
	for index := range candidates {
		if c.hasUsableCandidateEntries(candidates[index : index+1]) {
			return candidates[index : index+1]
		}
	}
	return candidates
}

func (c candidateContext) hasUsableCandidateEntries(candidates []aliasCandidate) bool {
	for _, candidate := range candidates {
		for _, entry := range c.bank.Entries[candidate.name] {
			if c.validateEntry(entry).Status != "unusable" {
				return true
			}
		}
	}
	return false
}

type aliasCandidate struct {
	name       string
	tier       int
	kind       AliasKind
	equivalent bool
	span       PhoneSpan
}

func spanAt(spans []PhoneSpan, index int) PhoneSpan {
	if index < len(spans) {
		return spans[index]
	}
	return PhoneSpan{}
}

func explicitAliasCandidates(names []string, spans []PhoneSpan, kind AliasKind) []aliasCandidate {
	result := make([]aliasCandidate, 0, len(names))
	for tier, name := range names {
		if name = strings.TrimSpace(name); name != "" {
			result = append(result, aliasCandidate{name: name, tier: tier, kind: kind, span: spanAt(spans, tier)})
		}
	}
	return uniqueCandidates(result)
}

func explicitMainAliasCandidates(names, kinds []string, spans []PhoneSpan, fallback string) []aliasCandidate {
	result := make([]aliasCandidate, 0, len(names))
	for tier, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		kind := AliasOther
		if tier < len(kinds) {
			switch strings.ToLower(strings.TrimSpace(kinds[tier])) {
			case "cv":
				kind = AliasCV
			case "vcv":
				kind = AliasVCV
			case "vc":
				kind = AliasVC
			}
		}
		if name == fallback {
			kind = AliasCV
		}
		result = append(result, aliasCandidate{name: name, tier: tier, kind: kind, span: spanAt(spans, tier)})
	}
	return uniqueCandidates(result)
}

func (c candidateContext) preferOriginalKanaCandidates(candidates []aliasCandidate) []aliasCandidate {
	originals := make([]aliasCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		if !candidate.equivalent {
			originals = append(originals, candidate)
		}
	}
	if !c.hasUsableCandidateEntries(originals) {
		return candidates
	}

	result := make([]aliasCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		if !candidate.equivalent {
			result = append(result, candidate)
		}
	}
	return result
}

func affixCandidatesWithFallback(base []aliasCandidate, affix Affix, allowUnprefixed bool) []aliasCandidate {
	result := make([]aliasCandidate, 0, len(base)*2)
	for _, candidate := range base {
		affixed := candidate
		affixed.name = affix.Prefix + candidate.name + affix.Suffix
		result = append(result, affixed)
		if allowUnprefixed {
			candidate.tier++
			result = append(result, candidate)
		}
	}
	return uniqueCandidates(result)
}

// 専用録音がない場合の代替読み。一般的な近似に限る。
func equivalentKanaForms(mora string) []string {
	switch mora {
	case "を":
		return []string{"お"}
	case "ぢ":
		return []string{"じ"}
	case "づ":
		return []string{"ず"}
	case "ゐ":
		return []string{"い"}
	case "ゑ":
		return []string{"え"}
	// 専用録音がない外来音は、日本語の近い発音で代替する。
	case "ゔ":
		return []string{"ぶ"}
	case "ゔぁ":
		return []string{"ば"}
	case "ゔぃ":
		return []string{"び"}
	case "ゔぇ":
		return []string{"べ"}
	case "ゔぉ":
		return []string{"ぼ"}
	case "ゔゅ":
		return []string{"びゅ"}
	case "でゅ":
		return []string{"じゅ"}
	case "てゅ":
		return []string{"ちゅ"}
	case "ふゅ":
		return []string{"ひゅ"}
	case "くぁ", "くゎ":
		return []string{"か"}
	case "くぃ":
		return []string{"き"}
	case "くぇ":
		return []string{"け"}
	case "くぉ":
		return []string{"こ"}
	case "ぐぁ", "ぐゎ":
		return []string{"が"}
	case "ぐぃ":
		return []string{"ぎ"}
	case "ぐぇ":
		return []string{"げ"}
	case "ぐぉ":
		return []string{"ご"}
	case "きぇ":
		return []string{"け"}
	case "ぎぇ":
		return []string{"げ"}
	case "にぇ":
		return []string{"ね"}
	case "ひぇ":
		return []string{"へ"}
	case "びぇ":
		return []string{"べ"}
	case "ぴぇ":
		return []string{"ぺ"}
	case "みぇ":
		return []string{"め"}
	case "りぇ":
		return []string{"れ"}
	}
	return nil
}

// fallbackは同音候補への追加減点。
type aliasForm struct {
	text       string
	fallback   int
	equivalent bool
}

func toKatakana(value string) string {
	var result strings.Builder
	for _, r := range value {
		if r >= 'ぁ' && r <= 'ゖ' {
			r += 0x60
		}
		result.WriteRune(r)
	}
	return result.String()
}

func uniqueCandidates(values []aliasCandidate) []aliasCandidate {
	indices := map[string]int{}
	result := make([]aliasCandidate, 0, len(values))
	for _, value := range values {
		if index, ok := indices[value.name]; ok {
			result[index].tier = min(result[index].tier, value.tier)
			result[index].equivalent = result[index].equivalent && value.equivalent
			if result[index].kind == AliasOther {
				result[index].kind = value.kind
			}
		} else {
			indices[value.name] = len(result)
			result = append(result, value)
		}
	}
	return result
}

func candidateNames(candidates []aliasCandidate) []string {
	result := make([]string, len(candidates))
	for index, candidate := range candidates {
		result[index] = candidate.name
	}
	return result
}

func isWildcardAlias(alias string) bool {
	parts := strings.Fields(alias)
	return len(parts) >= 2 && strings.Contains(parts[0], "*")
}
