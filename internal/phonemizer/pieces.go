package phonemizer

import (
	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

type aliasPiece struct {
	names                 []string
	first, boundary, last int
	part                  float64
	release               bool
}

func assignPieces(hints []voicebank.AliasHints, morae []linguistics.Mora, pieces []aliasPiece) {
	var owner, nucleus []int
	for i, mora := range morae {
		vowel := len(owner)
		for _, phone := range mora.Phones {
			if phone.Role != "onset" {
				break
			}
			vowel++
		}
		nucleus = append(nucleus, vowel)
		for range mora.Phones {
			owner = append(owner, i)
		}
	}
	filled := make([]bool, len(morae))
	for _, piece := range pieces {
		at := min(piece.boundary, piece.last)
		mora := owner[at]
		spans := make([]voicebank.PhoneSpan, len(piece.names))
		for i := range spans {
			spans[i] = voicebank.PhoneSpan{First: piece.first - nucleus[mora], Boundary: piece.boundary - nucleus[mora], Last: piece.last - nucleus[mora], Part: piece.part, Release: piece.release}
		}
		h := &hints[mora]
		switch {
		case !filled[mora] && piece.boundary <= piece.last && piece.last >= nucleus[mora]:
			filled[mora] = true
			h.Main, h.MainSpans, h.MainFirstAvailable = piece.names, spans, true
		case !filled[mora]:
			h.Onsets, h.OnsetSpans = append(h.Onsets, piece.names), append(h.OnsetSpans, spans)
		default:
			h.Endings, h.EndingSpans, h.EndingPhones = append(h.Endings, piece.names), append(h.EndingSpans, spans), append(h.EndingPhones, nil)
		}
	}
	for i := range hints {
		h := &hints[i]
		if last := len(h.Onsets) - 1; !filled[i] && last >= 0 {
			h.Main, h.MainSpans, h.MainFirstAvailable = h.Onsets[last], h.OnsetSpans[last], true
			h.Onsets, h.OnsetSpans = h.Onsets[:last], h.OnsetSpans[:last]
		} else if !filled[i] {
			h.Covered = true
		}
	}
}
