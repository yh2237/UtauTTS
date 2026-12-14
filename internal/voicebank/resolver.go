package voicebank

import (
	"fmt"
	"strings"

	"github.com/yh2237/UtauTTS/internal/connection"
	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/oto"
)

type Selection struct {
	Position            int
	Mora                linguistics.Mora
	Alias               string
	Kind                AliasKind
	Composite           bool
	Transition          *Selection
	Endings             []Selection
	EndingIndex         int
	CodaPhones          []string
	CodaStart           int
	FallbackTier        int
	Entry               oto.Entry
	Candidates          []string
	CandidateCount      int
	TargetScore         float64
	PreferenceScore     float64
	TransitionScore     float64
	JoinScore           float64
	TransitionJoinScore float64
	PathScore           float64
	SubbankID           string
	Color               string
	RequestedTone       string
	ResolvedTone        string
	EntryStatus         string
	EntryValidation     []string
	CandidateRejections []CandidateRejection
}

type CandidateRejection struct {
	Alias  string
	Source string
	Reason string
}

const (
	maxCandidatesPerPosition = 32
	// 同一録音への偏りを避け、別録音の候補を残す。
	minDistinctSourceCandidates = 4
)

type ResolveConfig struct {
	MetadataOnly bool
	Tone         string
	Color        string
	AliasPolicy  AliasPolicy
	Aliases      []AliasHints
}

type MissingAliasError struct {
	Position            int
	Mora                string
	Candidates          []string
	CandidateRejections []CandidateRejection
}

func (e *MissingAliasError) Error() string {
	message := fmt.Sprintf("no voicebank entry for mora %q at position %d (tried: %s)", e.Mora, e.Position, strings.Join(e.Candidates, ", "))
	if len(e.CandidateRejections) > 0 {
		message += fmt.Sprintf("; rejected %d unusable candidate(s)", len(e.CandidateRejections))
	}
	return message
}

func (b *Bank) Resolve(morae []linguistics.Mora) ([]Selection, error) {
	return b.ResolveWithConfig(morae, ResolveConfig{})
}

func (b *Bank) ResolveAtTone(morae []linguistics.Mora, tone string) ([]Selection, error) {
	return b.ResolveWithConfig(morae, ResolveConfig{Tone: tone})
}

func (b *Bank) ResolveWithConfig(morae []linguistics.Mora, cfg ResolveConfig) ([]Selection, error) {
	policy := cfg.AliasPolicy
	if policy == "" {
		policy = AliasPolicyAuto
	}
	if !policy.valid() {
		return nil, fmt.Errorf("unknown alias policy %q", policy)
	}
	layers, err := b.candidateLayersDiagnostic(morae, cfg, policy, nil)
	if err != nil {
		return nil, err
	}
	return selectBestPaths(layers, b.joinExtractor(cfg)), nil
}

func (b *Bank) joinExtractor(cfg ResolveConfig) *connection.Extractor {
	if cfg.MetadataOnly {
		return nil
	}
	if b.extractor == nil {
		return connection.NewExtractor()
	}
	return b.extractor
}

func (b *Bank) candidateLayersWithPolicy(morae []linguistics.Mora, tone, color string, policy AliasPolicy) ([][]Selection, error) {
	return b.candidateLayersDiagnostic(morae, ResolveConfig{Tone: tone, Color: color}, policy, nil)
}

func aliasesAt(aliases []AliasHints, position int) *AliasHints {
	if position < 0 || position >= len(aliases) || aliases[position].Empty() {
		return nil
	}
	return &aliases[position]
}

func (b *Bank) candidateLayersDiagnostic(morae []linguistics.Mora, cfg ResolveConfig, policy AliasPolicy, missing *[]MissingAliasError) ([][]Selection, error) {
	tone, color, aliases := cfg.Tone, cfg.Color, cfg.Aliases
	layers := make([][]Selection, 0, len(morae))
	affix, subbank, hasAffix := b.AffixForToneAndColor(tone, color)
	requestedTone := strings.ToUpper(strings.TrimSpace(tone))
	if requestedTone == "" {
		requestedTone = DefaultTone
	}
	resolvedTone := requestedTone
	if subbank.Tone != "" {
		resolvedTone = subbank.Tone
	}
	if strings.TrimSpace(color) != "" && len(b.Subbanks) > 0 && !hasAffix {
		return nil, fmt.Errorf("voicebank color %q has no subbank for tone %q", color, tone)
	}
	search := candidateContext{
		metadataOnly: cfg.MetadataOnly, bank: b, policy: policy, affix: affix, hasAffix: hasAffix, subbank: subbank,
		requestedTone: requestedTone, resolvedTone: resolvedTone,
	}
	previousVowel := ""
	phraseStart := true
	var previousLayer []Selection
	for position, mora := range morae {
		if mora.Pause {
			layers = append(layers, nil)
			previousVowel = ""
			phraseStart = true
			previousLayer = nil
			continue
		}
		candidates, failure := search.positionCandidates(position, mora, aliasesAt(aliases, position), previousVowel, phraseStart, previousLayer)
		if failure != nil {
			if missing == nil {
				return nil, failure
			}
			*missing = append(*missing, *failure)
		}
		layers = append(layers, candidates)
		previousLayer = candidates
		previousVowel = mora.Vowel
		phraseStart = false
	}
	return layers, nil
}

type candidateContext struct {
	metadataOnly  bool
	bank          *Bank
	policy        AliasPolicy
	affix         Affix
	hasAffix      bool
	subbank       Subbank
	requestedTone string
	resolvedTone  string
}
