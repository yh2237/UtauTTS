//go:build !js

package classic

import (
	"path/filepath"
	"strings"

	"github.com/yh2237/UtauTTS/internal/render/flags"
)

func primary(flag, name, abbr, group string, minV, maxV, defV float64, source string) flags.Descriptor {
	return flags.Numerical(flag, name, abbr, group, minV, maxV, defV, source).Primary()
}

func phrase(flag, name, abbr, group string, minV, maxV, defV float64, source string) flags.Descriptor {
	return flags.Numerical(flag, name, abbr, group, minV, maxV, defV, source).Phrase()
}

// builtinProfileは定番のリサンプラーをファイル名で見分け、.yamlがないときのフラグの定義を返す。
func builtinProfile(executablePath string) ([]flags.Descriptor, bool) {
	base := strings.ToLower(filepath.Base(executablePath))
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	const src = "profile"

	switch {
	case strings.Contains(stem, "moresampler"):
		return []flags.Descriptor{
			primary("g", "Gender", "gen", "timbre", -100, 100, 0, src),
			primary("Mt", "Tenseness", "mt", "timbre", -100, 100, 0, src),
			primary("Mb", "Breathiness", "mb", "breath", -100, 100, 0, src),
			primary("Mo", "Mouth Opening", "mo", "timbre", -100, 100, 0, src),
			primary("b", "Consonant", "b", "breath", -20, 100, 0, src),
			flags.Numerical("ME", "Formant Emphasis", "me", "timbre", -100, 100, 0, src),
			flags.Numerical("Mr", "Singer's Formant", "mr", "timbre", -100, 100, 0, src),
			flags.Numerical("Md", "Dryness", "md", "timbre", -100, 100, 0, src),
			flags.Numerical("Mp", "Pitch Jitter", "mp", "pitch", 0, 100, 0, src),
			flags.Numerical("MG", "Growl", "mg", "pitch", 0, 100, 0, src),
			flags.Numerical("MC", "Coarseness", "mc", "pitch", 0, 100, 0, src),
			flags.Numerical("MD", "Distortion", "mdst", "pitch", 0, 100, 0, src),
			flags.Numerical("Ms", "Stabilization", "ms", "pitch", 0, 10, 0, src),
			flags.Numerical("A", "Pitch Amplitude", "a", "dynamics", -100, 100, 0, src),
			phrase("P", "Peak Compressor", "p", "dynamics", 0, 100, 86, src),
			flags.Numerical("t", "Pitch Shift", "t", "pitch", -1200, 1200, 0, src),
			flags.Toggle("e", "Stretch Mode", "e", "mode", src),
			flags.Toggle("Me", "Force Stretch", "mef", "mode", src),
			flags.Toggle("u", "Unmodified", "u", "mode", src),
		}, true

	case strings.Contains(stem, "hifisampler"):
		return []flags.Descriptor{
			primary("g", "Gender", "gen", "timbre", -100, 100, 0, src),
			primary("Ht", "Tension", "ht", "timbre", -100, 100, 0, src),
			primary("Ho", "Openness", "ho", "timbre", -100, 100, 0, src),
			primary("Hb", "Breathiness", "hb", "breath", 0, 500, 100, src),
			primary("Hv", "Voicing", "hv", "breath", 0, 150, 100, src),
			flags.Numerical("Hg", "Growl", "hg", "pitch", 0, 100, 0, src),
			phrase("P", "Peak Compressor", "p", "dynamics", 0, 100, 86, src),
			flags.Numerical("t", "Pitch Shift", "t", "pitch", -1200, 1200, 0, src),
			flags.Toggle("He", "Mel Loop Mode", "he", "mode", src),
		}, true

	case strings.Contains(stem, "straycat"):
		return []flags.Descriptor{
			primary("g", "Gender", "gen", "timbre", -100, 100, 0, src),
			primary("B", "Breathiness", "bre", "breath", 0, 100, 50, src),
			primary("Ht", "Tension", "ht", "timbre", -100, 100, 0, src),
			primary("Ho", "Openness", "ho", "timbre", -100, 100, 0, src),
			primary("Hv", "Voicing", "hv", "breath", 0, 150, 100, src),
			flags.Numerical("Hg", "Growl", "hg", "pitch", 0, 100, 0, src),
			phrase("P", "Peak Compressor", "p", "dynamics", 0, 100, 86, src),
			flags.Numerical("t", "Pitch Shift", "t", "pitch", -1200, 1200, 0, src),
			flags.Toggle("He", "Loop Mode", "he", "mode", src),
		}, true

	case strings.Contains(stem, "kuresampler"):
		return []flags.Descriptor{
			primary("g", "Gender", "gen", "timbre", -100, 100, 0, src),
			primary("B", "Breathiness", "bre", "breath", 0, 100, 50, src),
			primary("eb", "End Breathiness", "eb", "breath", 0, 100, 0, src),
			primary("gw", "Growl", "gw", "pitch", 0, 500, 0, src),
			flags.Numerical("vf", "Vocal Fry", "vf", "pitch", -500, 500, 0, src),
			flags.Numerical("A", "Pitch Amplitude", "a", "dynamics", -100, 100, 0, src),
			phrase("P", "Peak Compressor", "p", "dynamics", 0, 100, 86, src),
			flags.Numerical("t", "Pitch Shift", "t", "pitch", -100, 100, 0, src),
			flags.Toggle("e", "Stretch Mode", "e", "mode", src),
			flags.Toggle("l", "Loop Mode", "l", "mode", src),
		}, true

	case strings.Contains(stem, "fresamp"):
		return []flags.Descriptor{
			primary("g", "Gender", "gen", "timbre", -100, 100, 0, src),
			primary("B", "Breathiness", "bre", "breath", 0, 100, 50, src),
			primary("Y", "Brightness", "y", "timbre", 0, 100, 100, src),
			primary("H", "Lowpass", "h", "timbre", 0, 99, 0, src),
			primary("C", "Clearness", "c", "timbre", 0, 100, 0, src),
			flags.Numerical("b", "Consonant Breathiness", "b", "breath", 0, 100, 0, src),
			flags.Numerical("F", "Formant Filter", "f", "timbre", 0, 10, 3, src),
			flags.Numerical("L", "Fixed Formant", "l", "timbre", 0, 20, 0, src),
			phrase("P", "Peak Compressor", "p", "dynamics", 0, 100, 86, src),
			flags.Numerical("t", "Pitch Shift", "t", "pitch", -1200, 1200, 0, src),
			flags.Toggle("e", "Stretch Mode", "e", "mode", src),
			flags.Toggle("W", "Robot", "w", "pitch", src),
		}, true

	case strings.Contains(stem, "tn_fnds"):
		return []flags.Descriptor{
			primary("g", "Gender", "gen", "timbre", -100, 100, 0, src),
			primary("B", "Breathiness", "bre", "breath", 0, 100, 50, src),
			primary("O", "Strength", "o", "timbre", -100, 100, 0, src),
			phrase("P", "Peak Compressor", "p", "dynamics", 0, 100, 86, src),
			flags.Numerical("t", "Pitch Shift", "t", "pitch", -1200, 1200, 0, src),
			flags.Toggle("e", "Stretch Mode", "e", "mode", src),
		}, true

	case strings.Contains(stem, "tips") || strings.Contains(stem, "doppeltler"):
		return []flags.Descriptor{
			primary("g", "Gender", "gen", "timbre", -100, 100, 0, src),
			primary("B", "Breathiness", "bre", "breath", 0, 100, 50, src),
			phrase("P", "Peak Compressor", "p", "dynamics", 0, 100, 86, src),
			flags.Numerical("t", "Pitch Shift", "t", "pitch", -1200, 1200, 0, src),
		}, true

	case stem == "resampler" || strings.HasPrefix(stem, "resampler"):
		return []flags.Descriptor{
			primary("g", "Gender", "gen", "timbre", -100, 100, 0, src),
			primary("B", "Breathiness", "bre", "breath", 0, 100, 50, src),
			primary("Y", "Vowel Breathiness", "y", "breath", 0, 100, 100, src),
			primary("H", "Lowpass", "h", "timbre", 0, 99, 0, src),
			primary("C", "Highpass", "c", "timbre", 0, 100, 0, src),
			flags.Numerical("b", "Breathiness (After Synthesis)", "b", "breath", 0, 100, 0, src),
			flags.Numerical("F", "Formant Filter", "f", "timbre", 0, 10, 3, src),
			flags.Numerical("L", "Fixed Formant", "l", "timbre", 0, 20, 0, src),
			phrase("P", "Peak Compressor", "p", "dynamics", 0, 100, 86, src),
			flags.Numerical("t", "Pitch Shift", "t", "pitch", -1200, 1200, 0, src),
			flags.Toggle("W", "Robot", "w", "pitch", src),
		}, true
	}
	return nil, false
}

func fallbackDescriptors() []flags.Descriptor {
	const src = "fallback"
	return []flags.Descriptor{
		primary("g", "Gender", "gen", "timbre", -100, 100, 0, src),
		primary("B", "Breathiness", "bre", "breath", 0, 100, 50, src),
		primary("H", "Lowpass", "h", "timbre", 0, 99, 0, src),
		phrase("P", "Peak Compressor", "p", "dynamics", 0, 100, 86, src),
		flags.Numerical("t", "Pitch Shift", "t", "pitch", -1200, 1200, 0, src),
	}
}
