package tts

import (
	"github.com/yh2237/UtauTTS/internal/acousticmodel"
	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/phoneprosody"
	"github.com/yh2237/UtauTTS/internal/spectralenvelope"
)

var spanishProfile = syllableProfile{
	defaultWaveformProfile: defaultWaveformProfile{language: linguistics.LanguageSpanish},
	prosody:                phoneprosody.SpanishFromFile,
	acoustic:               acousticmodel.SpanishFromFile,
	interrogatives: map[string]bool{
		"ke": true, "kjen": true, "kjem": true, "kjeŋ": true, "kjenes": true, "komo": true, "donde": true, "adonde": true, "kwando": true,
		"kwal": true, "kwales": true, "kwanto": true, "kwanta": true, "kwantos": true, "kwantas": true,
	},
	voiceless: map[string]bool{"p": true, "t": true, "k": true, "f": true, "θ": true, "s": true, "x": true, "ʧ": true},
	open:      map[string]bool{"β": true, "ð": true, "ɣ": true},
	manners: map[string]spectralenvelope.Manner{
		"p": spectralenvelope.Recorded, "t": spectralenvelope.Recorded, "k": spectralenvelope.Recorded,
		"b": spectralenvelope.Recorded, "d": spectralenvelope.Recorded, "ɡ": spectralenvelope.Recorded,
		"f": spectralenvelope.Recorded, "θ": spectralenvelope.Recorded, "s": spectralenvelope.Recorded, "x": spectralenvelope.Recorded, "ʧ": spectralenvelope.Recorded,
		"m": spectralenvelope.Nasal, "n": spectralenvelope.Nasal, "ŋ": spectralenvelope.Nasal, "ɲ": spectralenvelope.Nasal,
		"β": spectralenvelope.Approximant, "ð": spectralenvelope.Approximant, "ɣ": spectralenvelope.Approximant,
		"l": spectralenvelope.Approximant, "ɾ": spectralenvelope.Approximant, "r": spectralenvelope.Approximant, "ʎ": spectralenvelope.Approximant,
		"ʝ": spectralenvelope.Approximant, "j": spectralenvelope.Approximant, "w": spectralenvelope.Approximant,
	},
	loudness: map[string]float64{"p": 0.43, "t": 0.5, "k": 0.5, "f": 0.51, "θ": 0.62, "s": 0.73, "x": 0.54, "ʧ": 0.85},
	levels: syllableLevels{
		phoneDB: map[string]float64{
			"a": -0.2, "e": -0.4, "i": -2.5, "o": -0.6, "u": -2.5, "j": -0.6, "w": 0.7,
			"p": -7.7, "t": -7.9, "k": -10.2, "b": -3.4, "d": -3.1, "ɡ": -2.8, "ʧ": -3.1,
			"β": -6.5, "ð": -7.2, "ɣ": -8.6, "f": -17.8, "θ": -10.6, "s": -9.0, "x": -14.5,
			"ʝ": -5.8, "ʎ": -5.9, "m": -3.3, "n": -3.2, "ŋ": -3.2, "ɲ": -2.8, "l": -3.0, "ɾ": -4.7, "r": -5.3,
		},
		stressDB: 2.2, finalVowelDB: -4.4, finalCodaDB: -4.1,
		slopeDB: 3.7,
	},
	adaptationTexts: []string{
		"Mi padre llevó a los niños pequeños a una playa tranquila esta mañana.",
		"Ella siempre guarda unos cuantos libros junto al sofá amarillo.",
		"El juez les dio a los dos muchachos una elección entre el trabajo y la escuela.",
		"Oímos un ruido extraño que venía del cuarto de máquinas.",
		"Pon las verduras frescas y el arroz en el plato grande de barro.",
		"Normalmente toma el café con azúcar y una tostada gruesa.",
		"Nada pudo impedir que el enorme barco cruzara el océano.",
		"Pregúntale a tu hermano si quieren visitar el zoológico el jueves.",
		"Nuestro profesor escribió la fecha equivocada en la página.",
		"El largo camino hacia la montaña estaba cubierto de nieve.",
		"Guillermo arregló el reloj ruidoso mientras Beatriz fregaba las tazas.",
		"La lluvia fuerte cayó toda la noche sobre los tejados del pueblo.",
	},
}
