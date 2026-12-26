package zh

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/mozillazg/go-pinyin"

	"github.com/yh2237/UtauTTS/internal/g2p"
	"github.com/yh2237/UtauTTS/internal/linguistics"
)

const chineseQuotes = `"'”‘’「」『』《》〈〉`

type chineseToken struct {
	reading, source string
	word            int
	end             bool
	pause           string
}

func chineseReadingTokens(text string, dictionary map[string]string) ([]chineseToken, error) {
	words, err := chineseWordList()
	if err != nil {
		return nil, fmt.Errorf("load Chinese word list: %w", err)
	}
	var keys []string
	for key, value := range dictionary {
		if key != "" && value != "" {
			keys = append(keys, key)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		if len(keys[i]) == len(keys[j]) {
			return keys[i] < keys[j]
		}
		return len(keys[i]) > len(keys[j])
	})
	dictionaryKey := func(text string) string {
		for _, key := range keys {
			if strings.HasPrefix(text, key) {
				return key
			}
		}
		return ""
	}
	var result []chineseToken
	word := 0
	add := func(source string, fields []string) {
		runes := []rune(source)
		for i, field := range fields {
			token := chineseToken{reading: field, word: word, end: i+1 == len(fields)}
			if len(runes) == len(fields) {
				token.source = string(runes[i])
			}
			result = append(result, token)
		}
		word++
	}
	text = Normalize(text)
	for len(text) > 0 {
		if key := dictionaryKey(text); key != "" {
			add(key, strings.Fields(dictionary[key]))
			text = text[len(key):]
			continue
		}
		if latin := leadingLatinRun(text); latin != "" {
			reading, ok := g2p.ForeignReading(linguistics.LanguageChinese, strings.ToLower(latin))
			if !ok {
				reading = ChineseLatinReading(latin)
			}
			fields := strings.Fields(reading)
			if len(fields) == 0 {
				return nil, fmt.Errorf("cannot convert %q to Pinyin; specify --reading", latin)
			}
			for i, field := range fields {
				result = append(result, chineseToken{reading: field, source: latin, word: word, end: i+1 == len(fields)})
			}
			text = text[len(latin):]
			word++
			continue
		}
		run := leadingHan(text)
		for i := 1; i < len(run); i++ {
			if dictionaryKey(text[len(string(run[:i])):]) != "" {
				run = run[:i]
			}
		}
		if len(run) > 0 {
			for _, segment := range words.segment(run) {
				fields, err := words.reading(segment)
				if err != nil {
					return nil, err
				}
				add(segment, fields)
			}
			text = text[len(string(run)):]
			continue
		}
		r, size := utf8.DecodeRuneInString(text)
		text = text[size:]
		if unicode.IsSpace(r) {
			continue
		}
		if !unicode.IsPunct(r) {
			return nil, fmt.Errorf("cannot convert %q to Pinyin; specify --reading", string(r))
		}
		switch {
		case len(result) == 0 || strings.ContainsRune(chineseQuotes, r):
		case result[len(result)-1].reading == "|":
			last := &result[len(result)-1]
			last.pause = linguistics.StrongerPauseKind(last.pause, chinesePauseKind(r))
		default:
			result = append(result, chineseToken{reading: "|", word: word, end: true, pause: chinesePauseKind(r)})
			word++
		}
	}
	return result, nil
}

func (l *wordList) reading(word string) ([]string, error) {
	if fields := strings.Fields(l.entries[word].reading); len(fields) > 0 {
		return fields, nil
	}
	args := pinyin.NewArgs()
	args.Style = pinyin.Tone3
	var fields []string
	for _, r := range word {
		value := l.entries[string(r)].reading
		if value == "" {
			values := pinyin.SinglePinyin(r, args)
			if len(values) == 0 {
				return nil, fmt.Errorf("cannot convert %q to Pinyin; specify --reading", string(r))
			}
			value = values[0]
			if PinyinTone(value) == 0 {
				value += "5"
			}
		}
		fields = append(fields, value)
	}
	return fields, nil
}

func chinesePauseKind(r rune) string {
	switch r {
	case '。', '.', '!', '！':
		return linguistics.PauseKindPeriod
	case '?', '？':
		return linguistics.PauseKindQuestion
	case '…':
		return linguistics.PauseKindEllipsis
	case ',', '，', ':', '：', ';', '；', '—':
		return linguistics.PauseKindComma
	}
	return linguistics.PauseKindOther
}

// leadingLatinRunは、文の先頭にあるラテン文字・数字の並びを返す。
func leadingLatinRun(text string) string {
	for i := 0; i < len(text); i++ {
		c := text[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			continue
		}
		return text[:i]
	}
	return text
}
