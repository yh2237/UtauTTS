package tts

import "github.com/yh2237/UtauTTS/internal/linguistics"

type Language struct {
	ID          string   `json:"id"`
	Phonemizers []string `json:"phonemizers"`
}

func Languages() []Language {
	languages := make([]Language, len(linguistics.Languages))
	for i, language := range linguistics.Languages {
		languages[i] = Language{ID: language.Code, Phonemizers: language.AllPhonemizers()}
	}
	return languages
}
