package tts

import (
	"github.com/yh2237/UtauTTS/internal/g2p"
	"github.com/yh2237/UtauTTS/internal/phonemizer"
)

type Language struct {
	ID          string   `json:"id"`
	Phonemizers []string `json:"phonemizers"`
}

func Languages() []Language {
	ids := phonemizer.Languages()
	languages := make([]Language, len(ids))
	for index, id := range ids {
		languages[index] = Language{ID: id, Phonemizers: g2p.Phonemizers(id)}
	}
	return languages
}
