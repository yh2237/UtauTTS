package tts

import (
	"testing"

	"github.com/yh2237/UtauTTS/internal/g2p/en"
	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/phonetics"
)

func TestConsonantsHaveSoundClass(t *testing.T) {
	check := func(language, symbol string) {
		if phonetics.MannerOf(linguistics.ConsonantSound(language, symbol)) == phonetics.NotConsonant {
			t.Errorf("%s consonant %q has no sound class", language, symbol)
		}
	}
	morae, err := linguistics.ParseKana("かきゃがぎゃさしざじたちつだなにゃはひゃふばびゃぱぴゃまみゃやらりゃわゔ")
	if err != nil {
		t.Fatal(err)
	}
	for _, mora := range morae {
		check(linguistics.LanguageJapanese, mora.Consonant)
	}
	for symbol := range englishPhoneLevelDB {
		if !en.IsVowel(symbol) {
			check(linguistics.LanguageEnglish, symbol)
		}
	}
	for symbol := range chineseConsonantLevelDB {
		check(linguistics.LanguageChinese, symbol)
	}
	for _, profile := range []syllableProfile{spanishProfile, portugueseProfile, koreanProfile} {
		for symbol := range profile.levels.phoneDB {
			if !phonetics.IsVowel(symbol) {
				check(profile.language, symbol)
			}
		}
	}
}
