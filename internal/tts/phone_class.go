package tts

import (
	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/phonetics"
	"github.com/yh2237/UtauTTS/internal/spectralenvelope"
)

func isObstruent(language, symbol string) bool {
	return phonetics.IsObstruent(linguistics.ConsonantSound(language, symbol))
}

func isVoiceless(language, symbol string) bool {
	sound := linguistics.ConsonantSound(language, symbol)
	return phonetics.IsObstruent(sound) && !phonetics.IsVoiced(sound)
}

func envelopeManner(language, symbol string) spectralenvelope.Manner {
	switch phonetics.MannerOf(linguistics.ConsonantSound(language, symbol)) {
	case phonetics.NotConsonant:
		return spectralenvelope.Vowel
	case phonetics.Stop:
		return spectralenvelope.Stop
	case phonetics.Affricate:
		return spectralenvelope.Affricate
	case phonetics.Fricative:
		return spectralenvelope.Fricative
	case phonetics.Nasal:
		return spectralenvelope.Nasal
	}
	return spectralenvelope.Approximant
}
