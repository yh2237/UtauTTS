package ja

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/yh2237/UtauTTS/internal/g2p"
	"github.com/yh2237/UtauTTS/internal/linguistics"
)

type analyzer struct{}

func init() {
	g2p.Register(analyzer{})
}

func (analyzer) Language() string          { return linguistics.LanguageJapanese }
func (analyzer) DefaultPhonemizer() string { return linguistics.PhonemizerJapanese }
func (analyzer) Phonemizers() []string     { return []string{linguistics.PhonemizerJapanese} }
func (analyzer) Normalize(text string) string {
	return text
}

func (analyzer) Analyze(ctx context.Context, input g2p.Input) (linguistics.Utterance, error) {
	phonemizer := strings.ToLower(strings.TrimSpace(input.Phonemizer))
	if phonemizer == "" {
		phonemizer = linguistics.PhonemizerJapanese
	}
	if phonemizer != linguistics.PhonemizerJapanese {
		return linguistics.Utterance{}, fmt.Errorf("unsupported phonemizer %q for language %q", phonemizer, linguistics.LanguageJapanese)
	}
	reading := input.Reading
	if strings.TrimSpace(reading) == "" {
		text := ApplyDictionaryForAnalysis(input.Text, input.Dictionary)
		if strings.IndexFunc(text, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }) >= 0 {
			predicted, used, err := g2p.PredictUniG2P(ctx, input, "ja", "kana_pron", uniG2POverrides(input.Dictionary))
			if err != nil {
				return linguistics.Utterance{}, fmt.Errorf("convert text to reading: %w", err)
			}
			if used {
				reading = predicted
			} else {
				if input.Reader == nil {
					return linguistics.Utterance{}, errors.New("convert text to reading: no reader for Japanese text")
				}
				reading, err = input.Reader(ctx, text)
				if err != nil {
					return linguistics.Utterance{}, fmt.Errorf("convert text to reading: %w", err)
				}
			}
		}
	}
	morae, err := linguistics.ParseKana(reading)
	if err != nil {
		return linguistics.Utterance{}, err
	}
	return linguistics.Utterance{
		Language:   linguistics.LanguageJapanese,
		Phonemizer: phonemizer,
		Text:       input.Text,
		Reading:    reading,
		Morae:      morae,
	}, nil
}

func uniG2POverrides(dictionary map[string]string) []g2p.OverrideRule {
	if len(dictionary) == 0 {
		return nil
	}
	rules := make([]g2p.OverrideRule, 0, len(dictionary))
	for surface, reading := range dictionary {
		surface = strings.TrimSpace(surface)
		reading = normalizeDictionaryReading(reading)
		if surface == "" || reading == "" {
			continue
		}
		rules = append(rules, g2p.OverrideRule{Surface: surface, Reading: reading})
	}
	return rules
}
