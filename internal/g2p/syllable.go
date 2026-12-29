package g2p

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/yh2237/UtauTTS/internal/linguistics"
)

type SyllableAnalyzer struct {
	Code           string
	NormalizeText  func(string) string
	Tokens         func(text string) []SyllableToken
	Word           func(token SyllableToken, previous string, inSentence bool) (string, error)
	AcrossWords    func(fields []string)
	Phones         func(linguistics.Mora) []linguistics.Phone
	JoinHyphenated bool
}

type SyllableToken struct {
	Word       string
	Pause      string
	Spelled    bool
	Hyphenated bool
}

func (a SyllableAnalyzer) Language() string             { return a.Code }
func (a SyllableAnalyzer) Normalize(text string) string { return a.NormalizeText(text) }
func (a SyllableAnalyzer) Analyze(_ context.Context, input Input) (linguistics.Utterance, error) {
	u, err := a.Parse(input.Text, input.Reading, input.Dictionary)
	u.Phonemizer = input.Phonemizer
	return u, err
}

func (a SyllableAnalyzer) Parse(text, reading string, dictionary map[string]string) (linguistics.Utterance, error) {
	formats := linguistics.FindLanguage(a.Code).AllPhonemizers()
	if len(formats) == 0 {
		return linguistics.Utterance{}, fmt.Errorf("unsupported language %q", a.Code)
	}
	if strings.TrimSpace(reading) == "" {
		var err error
		reading, err = a.Reading(text, dictionary)
		if err != nil {
			return linguistics.Utterance{}, err
		}
	}
	morae, _, err := linguistics.ParseSyllableReading(reading, a.Code)
	if err != nil {
		return linguistics.Utterance{}, err
	}
	for i, m := range morae {
		if !m.Pause {
			morae[i].Phones = a.Phones(m)
		}
	}
	return linguistics.Utterance{
		Language: a.Code, Phonemizer: formats[0],
		Text: text, Reading: reading, Morae: morae,
	}, nil
}

func (a SyllableAnalyzer) Reading(text string, dictionary map[string]string) (string, error) {
	text = a.NormalizeText(text)
	tokens := a.Tokens(text)
	dictionary = lowerSurfaces(dictionary)
	words := 0
	for _, token := range tokens {
		if token.Word != "" {
			words++
		}
	}
	if words == 0 {
		return "", fmt.Errorf("no pronounceable words in %q", text)
	}
	var fields []string
	previous, join := "", false
	for _, token := range tokens {
		if token.Pause != "" {
			if len(fields) > 0 {
				fields = append(fields, token.Pause)
			}
			previous, join = "", false
			continue
		}
		reading := dictionary[token.Word]
		if reading == "" {
			reading, _ = ForeignReading(a.Code, token.Word)
		}
		if reading == "" {
			var err error
			if reading, err = a.Word(token, previous, words > 1); err != nil {
				return "", err
			}
		}
		if join {
			fields[len(fields)-1] += "." + reading
		} else {
			fields = append(fields, reading)
		}
		previous, join = reading, a.JoinHyphenated && token.Hyphenated
	}
	a.AcrossWords(fields)
	return strings.Join(fields, " "), nil
}

func lowerSurfaces(dictionary map[string]string) map[string]string {
	lowered := make(map[string]string, len(dictionary))
	for _, surface := range slices.Sorted(maps.Keys(dictionary)) {
		lowered[strings.ToLower(norm.NFC.String(surface))] = dictionary[surface]
	}
	return lowered
}

func SplitSyllableTokens(text string, inWord func(rune) bool, spelledOut func(word string, mixedCase bool) bool) []SyllableToken {
	text = norm.NFC.String(text)
	mixedCase := strings.ToUpper(text) != text
	var tokens []SyllableToken
	var word strings.Builder
	flush := func(hyphenated bool) {
		if word.Len() > 0 {
			tokens = append(tokens, SyllableToken{
				Word: strings.ToLower(word.String()), Spelled: spelledOut(word.String(), mixedCase), Hyphenated: hyphenated,
			})
			word.Reset()
		}
	}
	for _, r := range text {
		if inWord(r) {
			word.WriteRune(r)
			continue
		}
		if r == '\'' || r == '’' {
			continue
		}
		flush(r == '-')
		pause := linguistics.SyllablePauseSymbol(r)
		if strings.ContainsRune("—–()[]", r) {
			pause = ","
		}
		if pause == "" {
			continue
		}
		if last := len(tokens) - 1; last >= 0 && tokens[last].Pause != "" {
			if tokens[last].Pause == "," {
				tokens[last].Pause = pause
			}
			continue
		}
		tokens = append(tokens, SyllableToken{Pause: pause})
	}
	flush(false)
	return tokens
}

func SplitDecimalComma(number string) (integer, fraction string) {
	if before, after, ok := strings.Cut(number, ","); ok {
		return strings.ReplaceAll(before, ".", ""), after
	}
	before, after, ok := strings.Cut(number, ".")
	switch {
	case !ok:
		return number, ""
	case strings.Contains(after, "."), len(after) == 3 && len(before) <= 3:
		return strings.ReplaceAll(number, ".", ""), ""
	}
	return before, after
}
