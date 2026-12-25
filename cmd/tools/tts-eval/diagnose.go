package main

import (
	"encoding/json"
	"fmt"
	"github.com/yh2237/UtauTTS/internal/atomicfile"
	"github.com/yh2237/UtauTTS/internal/g2p"
	_ "github.com/yh2237/UtauTTS/internal/g2p/all"
	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/phonemizer"
	"github.com/yh2237/UtauTTS/internal/tts"
	"github.com/yh2237/UtauTTS/internal/voicebank"
	"math"
	"os"
	"path/filepath"
	"strings"
)

func validatePrompts(prompts []prompt) error {
	seen := map[string]bool{}
	for _, p := range prompts {
		if strings.TrimSpace(p.ID) == "" || seen[p.ID] {
			return fmt.Errorf("empty or duplicate case ID %q", p.ID)
		}
		seen[p.ID] = true
		if strings.TrimSpace(p.Text) == "" && strings.TrimSpace(p.Reading) == "" {
			return fmt.Errorf("case %s has no text or reading", p.ID)
		}
		if _, _, err := g2p.ResolveLanguage(p.Language, p.Phonemizer); err != nil {
			return fmt.Errorf("case %s: %w", p.ID, err)
		}
		for _, duration := range p.MoraDurationsMS {
			if math.IsNaN(duration) || math.IsInf(duration, 0) || duration < 0 {
				return fmt.Errorf("case %s: invalid mora duration", p.ID)
			}
		}
		if p.PitchCurve != nil {
			if p.PitchCurve.FrameMS <= 0 || math.IsNaN(p.PitchCurve.FrameMS) || math.IsInf(p.PitchCurve.FrameMS, 0) || len(p.PitchCurve.Cents) == 0 {
				return fmt.Errorf("case %s: invalid pitch curve", p.ID)
			}
			for _, cent := range p.PitchCurve.Cents {
				if math.IsNaN(cent) || math.IsInf(cent, 0) {
					return fmt.Errorf("case %s: nonfinite pitch", p.ID)
				}
			}
		}
	}
	return nil
}

type diagnostic struct {
	ID           string                  `json:"id"`
	Text         string                  `json:"text"`
	InputReading string                  `json:"input_reading,omitempty"`
	Language     string                  `json:"language"`
	Phonemizer   string                  `json:"phonemizer"`
	Reading      string                  `json:"reading"`
	Units        []linguistics.Mora      `json:"units"`
	Lattice      *voicebank.LatticeAudit `json:"lattice,omitempty"`
	Coverage     *voicebank.Coverage     `json:"coverage,omitempty"`
	Stage        string                  `json:"error_stage,omitempty"`
	Error        string                  `json:"error,omitempty"`
}

func diagnoseCorpus(bankPath, out string, prompts []prompt) error {
	bank, err := voicebank.Load(bankPath)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(out), 0755); err != nil {
		return err
	}
	if err = os.Mkdir(out, 0755); err != nil {
		return err
	}
	rows := make([]diagnostic, 0, len(prompts))
	failed := false
	for _, p := range prompts {
		row := diagnostic{ID: p.ID, Text: p.Text, InputReading: p.Reading}
		row.Language, row.Phonemizer, row.Reading, row.Units, err = tts.ResolvePronunciation(tts.Config{Text: p.Text, Reading: p.Reading, Language: p.Language, Phonemizer: p.Phonemizer, Voicebank: bank})
		if err != nil {
			row.Stage = "frontend"
		} else {
			var aliases []voicebank.AliasHints
			if ph, ok := phonemizer.Lookup(row.Phonemizer); ok {
				aliases, err = ph.Aliases(linguistics.Utterance{
					Language: row.Language, Phonemizer: row.Phonemizer, Text: row.Text, Reading: row.Reading, Morae: row.Units,
				}, bank.AliasConfig("C4", ""))
				if err != nil {
					row.Stage = "frontend"
				}
			}
			if err == nil {
				resolveCfg := voicebank.ResolveConfig{Tone: "C4", Aliases: aliases}
				row.Coverage, err = bank.AuditCoverageWithConfig(row.Units, resolveCfg)
				if err != nil {
					return err
				}
				row.Lattice, err = bank.AuditLatticeWithConfig(row.Units, resolveCfg)
				if err != nil {
					row.Stage = "candidate_selection"
				}
			}
		}
		if err != nil {
			row.Error = err.Error()
			failed = true
		}
		rows = append(rows, row)
	}
	data, err := json.MarshalIndent(rows, "", "  ")
	if err != nil {
		return err
	}
	if err = atomicfile.WriteFile(filepath.Join(out, "diagnostics.json"), data); err != nil {
		return err
	}
	if err = writeCoverageSummary(out, rows); err != nil {
		return err
	}
	if failed {
		return fmt.Errorf("some diagnostic cases failed; see diagnostics.json")
	}
	return nil
}
