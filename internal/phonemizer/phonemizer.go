// Package phonemizerは言語解析の共通中間表現からUTAU波形合成用のエイリアス候補を作る。
package phonemizer

import (
	"fmt"
	"strings"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

// Phonemizerは言語ごとの発音形式からUTAU波形合成のエイリアス候補を生成する。
type Phonemizer interface {
	ID() string
	Language() string
	Aliases(utterance linguistics.Utterance, presamp voicebank.AliasConfig) ([]voicebank.AliasHints, error)
}

var phonemizers = append([]Phonemizer{
	japanesePhonemizer{},
	englishARPAsingPhonemizer{},
	englishSyllablePhonemizer{id: linguistics.PhonemizerEnglishDelta, symbols: deltaEnglishSymbols, spacedStart: true},
	englishSyllablePhonemizer{id: linguistics.PhonemizerEnglishVCCV, symbols: vccvEnglishSymbols},
	englishCVPhonemizer{},
	chineseCVVCPhonemizer{},
	syllablePhonemizer{id: linguistics.PhonemizerSpanish, language: linguistics.LanguageSpanish, spelling: spanishSpelling},
	syllablePhonemizer{id: linguistics.PhonemizerPortuguese, language: linguistics.LanguagePortuguese, spelling: portugueseSpelling},
	syllablePhonemizer{id: linguistics.PhonemizerKorean, language: linguistics.LanguageKorean, spelling: koreanSpelling},
}, approximatePhonemizers()...)

// Lookupは指定IDの波形合成用発音変換器を返す。
func Lookup(id string) (Phonemizer, bool) {
	id = strings.ToLower(strings.TrimSpace(id))
	for _, p := range phonemizers {
		if p.ID() == id {
			return p, true
		}
	}
	return nil, false
}

// Resolveは指定IDの波形合成用発音変換器を返し、未登録ならエラーを返す。
func Resolve(id string) (Phonemizer, error) {
	p, ok := Lookup(id)
	if !ok {
		return nil, fmt.Errorf("unsupported waveform phonemizer %q", id)
	}
	return p, nil
}
