package tts

import (
	"github.com/yh2237/UtauTTS/internal/acousticmodel"
	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/phoneprosody"
	"github.com/yh2237/UtauTTS/internal/spectralenvelope"
)

var portugueseProfile = syllableProfile{
	defaultWaveformProfile: defaultWaveformProfile{language: linguistics.LanguagePortuguese},
	prosody:                phoneprosody.PortugueseFromFile,
	acoustic:               acousticmodel.PortugueseFromFile,
	interrogatives: map[string]bool{
		"ke": true, "ki": true, "ke\u0303j\u0303": true, "komu": true, "o\u0303ʤi": true, "ao\u0303ʤi": true, "kwɐ\u0303du": true,
		"kwaw": true, "kwajs": true, "kwɐ\u0303tu": true, "kwɐ\u0303tɐ": true, "kwɐ\u0303tus": true, "kwɐ\u0303tɐs": true, "kwɐ\u0303tuz": true, "kwɐ\u0303tɐz": true,
	},
	weakInterrogatives: true,
	voiceless:          map[string]bool{"p": true, "t": true, "k": true, "f": true, "s": true, "ʃ": true, "x": true, "ʧ": true},
	manners: map[string]spectralenvelope.Manner{
		"p": spectralenvelope.Recorded, "t": spectralenvelope.Recorded, "k": spectralenvelope.Recorded,
		"b": spectralenvelope.Recorded, "d": spectralenvelope.Recorded, "ɡ": spectralenvelope.Recorded,
		"f": spectralenvelope.Recorded, "v": spectralenvelope.Recorded, "s": spectralenvelope.Recorded, "z": spectralenvelope.Recorded,
		"ʃ": spectralenvelope.Recorded, "ʒ": spectralenvelope.Recorded, "x": spectralenvelope.Recorded, "ʧ": spectralenvelope.Recorded, "ʤ": spectralenvelope.Recorded,
		"m": spectralenvelope.Nasal, "n": spectralenvelope.Nasal, "ɲ": spectralenvelope.Nasal,
		"l": spectralenvelope.Approximant, "ʎ": spectralenvelope.Approximant, "ɾ": spectralenvelope.Approximant,
		"j": spectralenvelope.Approximant, "w": spectralenvelope.Approximant, "j\u0303": spectralenvelope.Approximant, "w\u0303": spectralenvelope.Approximant,
	},
	loudness: map[string]float64{"p": 0.36, "t": 0.46, "k": 0.43, "f": 0.5, "s": 0.8, "ʃ": 0.9, "x": 0.72, "ʧ": 0.85},
	levels: syllableLevels{
		phoneDB: map[string]float64{
			"a": 1.3, "ɐ": -0.1, "e": 0.3, "ɛ": 0.9, "i": -3.3, "o": 0.5, "ɔ": 1.7, "u": -3.0,
			"ɐ\u0303": -0.4, "e\u0303": -1.9, "i\u0303": -2.3, "o\u0303": -0.8, "u\u0303": -2.3,
			"j": -1.1, "w": -0.6, "j\u0303": -3.0, "w\u0303": -2.0,
			"p": -8.6, "t": -8.5, "k": -9.5, "b": -3.4, "d": -3.6, "ɡ": -3.3, "ʧ": -4.1, "ʤ": -4.8,
			"f": -19.4, "v": -11.8, "s": -8.2, "z": -8.3, "ʃ": -4.5, "ʒ": -5.7, "x": -8.6,
			"m": -3.7, "n": -3.7, "ɲ": -1.4, "l": -2.8, "ʎ": -3.5, "ɾ": -4.8,
		},
		stressDB: 1.9, finalVowelDB: -5.7, finalCodaDB: -3.5,
		slopeDB: 3.4,
	},
	adaptationTexts: []string{
		"Meu pai levou os filhos pequenos para uma praia tranquila esta manhã.",
		"Ela sempre guarda alguns livros junto do sofá amarelo.",
		"O juiz deu aos dois rapazes uma escolha entre o trabalho e a escola.",
		"Ouvimos um barulho estranho que vinha da casa de máquinas.",
		"Ponha as verduras frescas e o arroz no prato grande de barro.",
		"Normalmente ele toma café com açúcar e uma torrada grossa.",
		"Nada pôde impedir que o enorme navio cruzasse o oceano.",
		"Pergunte ao seu irmão se eles querem visitar o zoológico na quinta-feira.",
		"Nossa professora escreveu a data errada na página do caderno.",
		"O longo caminho até a montanha estava coberto de neve.",
		"Guilherme consertou o relógio enquanto Beatriz lavava as xícaras.",
		"A chuva forte caiu a noite toda sobre os telhados da vila.",
	},
}
