package ko

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/yh2237/UtauTTS/internal/g2p"
	"github.com/yh2237/UtauTTS/internal/linguistics"
)

type analyzer struct{}

func init() { g2p.Register(analyzer{}) }

func (analyzer) Language() string             { return linguistics.LanguageKorean }
func (analyzer) Normalize(text string) string { return Normalize(text) }

func (analyzer) Analyze(_ context.Context, input g2p.Input) (linguistics.Utterance, error) {
	utterance, err := Parse(input.Text, input.Reading, input.Dictionary)
	utterance.Phonemizer = input.Phonemizer
	return utterance, err
}

func Parse(text, reading string, dictionary map[string]string) (linguistics.Utterance, error) {
	if strings.TrimSpace(reading) == "" {
		var err error
		if reading, err = Reading(text, dictionary); err != nil {
			return linguistics.Utterance{}, err
		}
	}
	reading = norm.NFC.String(reading)
	morae, err := parseReading(reading)
	if err != nil {
		return linguistics.Utterance{}, err
	}
	return linguistics.Utterance{
		Language: linguistics.LanguageKorean, Phonemizer: linguistics.PhonemizerKorean,
		Text: text, Reading: reading, Morae: morae,
	}, nil
}

func Reading(text string, dictionary map[string]string) (string, error) {
	text = Normalize(replaceSurfaces(text, dictionary))
	var fields, phrase []string
	flush := func() {
		fields = append(fields, pronounce(phrase, dictionary)...)
		phrase = nil
	}
	for _, token := range tokenize(text) {
		if token.Pause == "" {
			phrase = append(phrase, token.Word)
			continue
		}
		if flush(); len(fields) > 0 {
			fields = append(fields, token.Pause)
		}
	}
	flush()
	if len(fields) == 0 {
		return "", fmt.Errorf("no pronounceable words in %q", text)
	}
	return strings.Join(fields, " "), nil
}

func replaceSurfaces(text string, dictionary map[string]string) string {
	surfaces := slices.SortedFunc(maps.Keys(dictionary), func(a, b string) int { return cmp.Or(len(b)-len(a), strings.Compare(a, b)) })
	for _, surface := range surfaces {
		if surface == "" || strings.IndexFunc(surface, func(r rune) bool { return !isHangul(r) }) < 0 {
			continue
		}
		pattern := regexp.QuoteMeta(surface)
		if isASCIIWord(surface[0]) {
			pattern = `\b` + pattern
		}
		if isASCIIWord(surface[len(surface)-1]) {
			pattern += `\b`
		}
		text = regexp.MustCompile(`(?i)`+pattern).ReplaceAllLiteralString(text, dictionary[surface])
	}
	return text
}

func isASCIIWord(b byte) bool { return isLatin(rune(b)) || b >= '0' && b <= '9' }

func tokenize(text string) []g2p.SyllableToken {
	return g2p.SplitSyllableTokens(text, isHangul, func(string, bool) bool { return false })
}

func pronounce(phrase []string, dictionary map[string]string) []string {
	spoken := make([][]syllable, len(phrase))
	for i, word := range phrase {
		runes, s := spell(word, dictionary)
		alter(runes, s)
		if i > 0 {
			alterNext(phrase[i-1], word, s)
		}
		for j := range s {
			smoothVowel(&s[j])
		}
		for j := 0; j+1 < len(s); j++ {
			join(&s[j], &s[j+1])
		}
		if i > 0 {
			joinWords(&spoken[i-1][len(spoken[i-1])-1], &s[0])
		}
		spoken[i] = s
	}
	result := make([]string, len(spoken))
	for i, s := range spoken {
		for j := range s {
			smoothVowel(&s[j])
			if s[j].coda != 0 {
				s[j].coda = closed[s[j].coda]
			}
		}
		result[i] = composeAll(s)
	}
	return result
}

func parseReading(reading string) ([]linguistics.Mora, error) {
	var morae []linguistics.Mora
	var syllables []syllable
	fields := strings.Fields(reading)
	last := len(fields) - 1
	for last >= 0 && linguistics.IsSyllablePause(fields[last]) {
		last--
	}
	for index, field := range fields[:last+1] {
		if kind := linguistics.SyllablePauseKind(field); kind != "" {
			if len(morae) > 0 && !morae[len(morae)-1].Pause {
				morae = append(morae, linguistics.Mora{Language: linguistics.LanguageKorean, Text: field, Pause: true, PauseKind: kind})
				syllables = append(syllables, syllable{})
			}
			continue
		}
		runes := []rune(field)
		for i, r := range runes {
			if !isHangul(r) {
				return nil, fmt.Errorf("invalid Korean reading %q", field)
			}
			morae = append(morae, linguistics.Mora{
				Language: linguistics.LanguageKorean, WordIndex: index, WordEnd: i+1 == len(runes), Text: string(r),
			})
			syllables = append(syllables, decompose(r))
		}
	}
	if len(morae) == 0 {
		return nil, fmt.Errorf("no syllables in %q", reading)
	}
	addPhones(morae, syllables)
	return morae, nil
}
