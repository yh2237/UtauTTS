package refspeech

import (
	"fmt"
	"strings"

	"github.com/yh2237/UtauTTS/internal/linguistics"
)

type KokoroChineseProvider struct {
	kokoroVoice
}

func NewKokoroChineseProvider(service *Service) *KokoroChineseProvider {
	return &KokoroChineseProvider{kokoroVoice{service: service, id: kokoroChinese}}
}

func (p *KokoroChineseProvider) Language() string { return linguistics.LanguageChinese }

func (p *KokoroChineseProvider) Pieces(utterance linguistics.Utterance) ([]Piece, error) {
	reading := utterance.EffectiveReading()
	if strings.TrimSpace(reading) == "" {
		return nil, fmt.Errorf("Chinese reference synthesis needs a Pinyin reading")
	}
	fields := strings.Fields(reading)
	pieces := make([]Piece, 0, len(fields))
	part := 0
	for _, field := range fields {
		if field == "|" {
			if len(pieces) > 0 && pieces[len(pieces)-1].Part >= 0 {
				pieces = append(pieces, Piece{Symbols: ",", Part: -1})
			}
			continue
		}
		symbol, ok := pinyinToZhuyin(field)
		if !ok {
			return nil, fmt.Errorf("cannot read Pinyin syllable %q", field)
		}
		pieces = append(pieces, Piece{Symbols: symbol, Part: part})
		part++
	}
	if len(pieces) == 0 {
		return nil, fmt.Errorf("Chinese reference synthesis needs a Pinyin reading")
	}
	return pieces, nil
}

func (p *KokoroChineseProvider) AlignMoraTokens(pieces []Piece, timing Timing, utterance linguistics.Utterance) [][]int {
	return simpleMoraTokens(pieces, timing, utterance.Morae)
}
