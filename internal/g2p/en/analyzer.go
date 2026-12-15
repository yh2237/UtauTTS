package en

import (
	"context"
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

func (analyzer) Language() string          { return linguistics.LanguageEnglish }
func (analyzer) DefaultPhonemizer() string { return linguistics.PhonemizerEnglish }
func (analyzer) Phonemizers() []string {
	return []string{
		linguistics.PhonemizerEnglish,
		linguistics.PhonemizerEnglishDelta,
		linguistics.PhonemizerEnglishVCCV,
		linguistics.PhonemizerEnglishCV,
	}
}
func (analyzer) Normalize(text string) string { return Normalize(text) }

func (analyzer) Analyze(ctx context.Context, input g2p.Input) (linguistics.Utterance, error) {
	phonemizer := strings.ToLower(strings.TrimSpace(input.Phonemizer))
	if phonemizer == "" {
		phonemizer = linguistics.PhonemizerEnglish
	}
	if strings.TrimSpace(input.Reading) == "" {
		predicted, used, err := g2p.PredictUniG2P(ctx, input, "en", "arpabet", uniG2POverrides(input.Dictionary))
		if err != nil {
			return linguistics.Utterance{}, fmt.Errorf("convert text to ARPAbet: %w", err)
		}
		if used {
			reading, err := formatUniG2PEnglishReading(predicted)
			if err != nil {
				return linguistics.Utterance{}, err
			}
			return ParsePronunciation(phonemizer, input.Text, reading)
		}
	}
	return Parse(phonemizer, input.Text, input.Reading, input.Dictionary)
}

func uniG2POverrides(dictionary map[string]string) []g2p.OverrideRule {
	if len(dictionary) == 0 {
		return nil
	}
	rules := make([]g2p.OverrideRule, 0, len(dictionary))
	for surface, reading := range dictionary {
		surface = strings.TrimSpace(surface)
		reading = strings.TrimSpace(reading)
		if surface == "" || reading == "" {
			continue
		}
		rules = append(rules, g2p.OverrideRule{Surface: surface, Reading: reading})
	}
	return rules
}

func formatUniG2PEnglishReading(reading string) (string, error) {
	var parts []string
	var current []string
	flush := func() {
		if len(current) > 0 {
			parts = append(parts, strings.Join(current, " "))
			current = nil
		}
	}
	for _, token := range strings.Fields(reading) {
		if token == "/" {
			flush()
			continue
		}
		if isUniG2PPauseToken(token) {
			flush()
			if len(parts) > 0 && parts[len(parts)-1] != "SP" {
				parts = append(parts, "SP")
			}
			continue
		}
		if strings.EqualFold(token, "KH") {
			token = "CH"
		}
		current = append(current, token)
	}
	flush()
	if len(parts) == 0 {
		return "", fmt.Errorf("ARPAbet reading is empty")
	}
	return strings.Join(parts, " | "), nil
}

func isUniG2PPauseToken(token string) bool {
	hasPunctuation := false
	for _, r := range token {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return false
		}
		if unicode.IsPunct(r) || unicode.IsSymbol(r) {
			hasPunctuation = true
		}
	}
	return hasPunctuation
}

// ParsePronunciationはUniG2Pなどが生成した既存のARPAbet読みを既存語彙で作り直さず解析する。
func ParsePronunciation(phonemizer, text, pronunciation string) (linguistics.Utterance, error) {
	phonemizer = strings.ToLower(strings.TrimSpace(phonemizer))
	if phonemizer == "" {
		phonemizer = linguistics.PhonemizerEnglish
	}
	pronunciation = strings.TrimSpace(pronunciation)
	parsedWords, err := parseExplicitReading(pronunciation)
	if err != nil {
		return linguistics.Utterance{}, err
	}
	var morae []linguistics.Mora
	switch phonemizer {
	case linguistics.PhonemizerEnglish:
		morae, err = buildPhoneMorae(parsedWords, false)
	case linguistics.PhonemizerEnglishCV:
		morae, err = buildPhoneMorae(parsedWords, true)
	case linguistics.PhonemizerEnglishDelta, linguistics.PhonemizerEnglishVCCV:
		morae, err = buildSyllableMorae(parsedWords)
	default:
		return linguistics.Utterance{}, fmt.Errorf("unsupported phonemizer %q for language %q", phonemizer, linguistics.LanguageEnglish)
	}
	if err != nil {
		return linguistics.Utterance{}, err
	}
	return linguistics.Utterance{
		Language:   linguistics.LanguageEnglish,
		Phonemizer: phonemizer,
		Text:       text,
		Reading:    pronunciation,
		Words:      Words(text),
		Morae:      morae,
	}, nil
}

// Parseは英語の文またはARPAbet読みを指定された発音形式の粒度（音素単位／音節単位）で解析する。
func Parse(phonemizer, text, reading string, dictionary map[string]string) (linguistics.Utterance, error) {
	phonemizer = strings.ToLower(strings.TrimSpace(phonemizer))
	if phonemizer == "" {
		phonemizer = linguistics.PhonemizerEnglish
	}
	wordsText := Words(text)
	var pronunciation, automatic string
	var parsedWords [][]string
	if strings.TrimSpace(reading) != "" {
		pronunciation = strings.TrimSpace(reading)
		var err error
		parsedWords, err = parseExplicitReading(pronunciation)
		if err != nil {
			return linguistics.Utterance{}, err
		}
		if auto, _, err := wordsPronunciation(wordsText, dictionary); err == nil {
			automatic = auto
		}
	} else {
		var err error
		pronunciation, parsedWords, err = wordsPronunciation(wordsText, dictionary)
		if err != nil {
			return linguistics.Utterance{}, err
		}
		automatic = pronunciation
	}

	var morae []linguistics.Mora
	var err error
	switch phonemizer {
	case linguistics.PhonemizerEnglish:
		morae, err = buildPhoneMorae(parsedWords, false)
	case linguistics.PhonemizerEnglishCV:
		morae, err = buildPhoneMorae(parsedWords, true)
	case linguistics.PhonemizerEnglishDelta, linguistics.PhonemizerEnglishVCCV:
		morae, err = buildSyllableMorae(parsedWords)
	default:
		return linguistics.Utterance{}, fmt.Errorf("unsupported phonemizer %q for language %q", phonemizer, linguistics.LanguageEnglish)
	}
	if err != nil {
		return linguistics.Utterance{}, err
	}
	return linguistics.Utterance{
		Language:   linguistics.LanguageEnglish,
		Phonemizer: phonemizer,
		Text:       text,
		Reading:    pronunciation,
		Automatic:  automatic,
		Words:      wordsText,
		Morae:      morae,
	}, nil
}

func buildPhoneMorae(words [][]string, allowCVConsonants bool) ([]linguistics.Mora, error) {
	var morae []linguistics.Mora
	for wordIndex, word := range words {
		if len(word) == 1 && word[0] == "SP" {
			if len(morae) > 0 && !morae[len(morae)-1].Pause {
				morae = append(morae, linguistics.Mora{Pause: true})
			}
			continue
		}
		for phoneIndex, raw := range word {
			symbol := NormalizeARPAbet(raw)
			if symbol == "" {
				continue
			}
			validConsonant := IsARPAbetConsonant(symbol)
			if allowCVConsonants {
				validConsonant = IsCVConsonant(symbol)
			}
			if !IsVowel(symbol) && !validConsonant {
				return nil, fmt.Errorf("unsupported ARPAbet phoneme %q", raw)
			}
			mora := linguistics.Mora{
				Language:    linguistics.LanguageEnglish,
				WordIndex:   wordIndex,
				WordEnd:     phoneIndex+1 == len(word),
				Text:        symbol,
				Stress:      ARPAbetStress(raw),
				StressKnown: ARPAbetHasStress(raw),
			}
			if IsVowel(symbol) {
				mora.Vowel = symbol
				mora.DurationScale = 1
				mora.Phones = []linguistics.Phone{{Symbol: symbol, Role: "nucleus"}}
			} else {
				mora.Consonant = symbol
				mora.DurationScale = linguistics.PhoneWeight(symbol, "onset")
				mora.Phones = []linguistics.Phone{{Symbol: symbol, Role: "onset"}}
			}
			morae = append(morae, mora)
		}
	}
	MarkPhoneCodas(morae)
	return morae, nil
}

func buildSyllableMorae(words [][]string) ([]linguistics.Mora, error) {
	var syllableWords [][]Syllable
	for _, word := range words {
		if len(word) == 1 && word[0] == "SP" {
			syllableWords = append(syllableWords, nil)
			continue
		}
		syllables, err := SyllabifyWord(word)
		if err != nil {
			return nil, err
		}
		if len(syllables) == 0 {
			if len(syllableWords) == 0 || len(syllableWords[len(syllableWords)-1]) == 0 {
				return nil, fmt.Errorf("ARPAbet reading contains no vowel")
			}
			lastWord := syllableWords[len(syllableWords)-1]
			lastWord[len(lastWord)-1].Coda = append(lastWord[len(lastWord)-1].Coda, NormalizePhones(word)...)
			continue
		}
		syllableWords = append(syllableWords, syllables)
	}
	if len(syllableWords) == 0 {
		return nil, fmt.Errorf("ARPAbet reading contains no vowel")
	}

	morae := make([]linguistics.Mora, 0)
	for wordIndex, syllables := range syllableWords {
		if len(syllables) == 0 {
			if len(morae) > 0 && !morae[len(morae)-1].Pause {
				morae = append(morae, linguistics.Mora{Pause: true})
			}
			continue
		}
		for syllableIndex, syllable := range syllables {
			phones := SyllablePhones(syllable)
			phoneSymbols := make([]string, len(phones))
			for i, phone := range phones {
				phoneSymbols[i] = phone.Symbol
			}
			morae = append(morae, linguistics.Mora{
				Language:    linguistics.LanguageEnglish,
				WordIndex:   wordIndex,
				WordEnd:     syllableIndex+1 == len(syllables),
				Phones:      phones,
				Text:        strings.Join(phoneSymbols, " "),
				Consonant:   strings.Join(syllable.Onset, " "),
				Vowel:       syllable.Vowel,
				Stress:      syllable.Stress,
				StressKnown: syllable.StressKnown,
			})
		}
	}
	return morae, nil
}
