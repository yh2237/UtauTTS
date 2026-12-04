package flags

import (
	"path/filepath"
	"strings"
)

const (
	ScopeFrame  = "frame"
	ScopePhrase = "phrase"
)

type Descriptor struct {
	Flag    string   `json:"flag"`
	Name    string   `json:"name"`
	Abbr    string   `json:"abbr,omitempty"`
	Group   string   `json:"group,omitempty"`
	Type    string   `json:"type"` // numerical, toggle, options
	Min     float64  `json:"min,omitempty"`
	Max     float64  `json:"max,omitempty"`
	Default float64  `json:"default,omitempty"`
	Options []string `json:"options,omitempty"`
	Aliases []string `json:"aliases,omitempty"`
	Scope   string   `json:"scope,omitempty"` // frame (既定), phrase
	Primary bool     `json:"primary,omitempty"`
	Source  string   `json:"source,omitempty"` // builtin, manifest, profile, moreconfig, fallback
}

func numFlag(flag, name, abbr, group string, minV, maxV, defV float64, source string) Descriptor {
	return Descriptor{
		Flag: flag, Name: name, Abbr: abbr, Group: group,
		Type: "numerical", Min: minV, Max: maxV, Default: defV, Scope: ScopeFrame, Source: source,
	}
}

func primaryNumFlag(flag, name, abbr, group string, minV, maxV, defV float64, source string) Descriptor {
	d := numFlag(flag, name, abbr, group, minV, maxV, defV, source)
	d.Primary = true
	return d
}

func phraseNumFlag(flag, name, abbr, group string, minV, maxV, defV float64, source string) Descriptor {
	d := numFlag(flag, name, abbr, group, minV, maxV, defV, source)
	d.Scope = ScopePhrase
	return d
}

func toggleFlag(flag, name, abbr, group, source string) Descriptor {
	return Descriptor{
		Flag: flag, Name: name, Abbr: abbr, Group: group,
		Type: "toggle", Scope: ScopeFrame, Source: source,
	}
}

func withAliases(d Descriptor, aliases ...string) Descriptor {
	d.Aliases = aliases
	return d
}

// BuiltinResamplerProfileは定番の外部リサンプラーをファイル名から自動判別し、
// .yamlマニフェストがない場合の既定フラグ一覧を返す。
func BuiltinResamplerProfile(executablePath string) ([]Descriptor, bool) {
	base := strings.ToLower(filepath.Base(executablePath))
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	const src = "profile"

	switch {
	case strings.Contains(stem, "moresampler"):
		return []Descriptor{
			primaryNumFlag("g", "Gender", "gen", "timbre", -100, 100, 0, src),
			primaryNumFlag("Mt", "Tenseness", "mt", "timbre", -100, 100, 0, src),
			primaryNumFlag("Mb", "Breathiness", "mb", "breath", -100, 100, 0, src),
			primaryNumFlag("Mo", "Mouth Opening", "mo", "timbre", -100, 100, 0, src),
			primaryNumFlag("b", "Consonant", "b", "breath", -20, 100, 0, src),
			numFlag("ME", "Formant Emphasis", "me", "timbre", -100, 100, 0, src),
			numFlag("Mr", "Singer's Formant", "mr", "timbre", -100, 100, 0, src),
			numFlag("Md", "Dryness", "md", "timbre", -100, 100, 0, src),
			numFlag("Mp", "Pitch Jitter", "mp", "pitch", 0, 100, 0, src),
			numFlag("MG", "Growl", "mg", "pitch", 0, 100, 0, src),
			numFlag("MC", "Coarseness", "mc", "pitch", 0, 100, 0, src),
			numFlag("MD", "Distortion", "mdst", "pitch", 0, 100, 0, src),
			numFlag("Ms", "Stabilization", "ms", "pitch", 0, 10, 0, src),
			numFlag("A", "Pitch Amplitude", "a", "dynamics", -100, 100, 0, src),
			phraseNumFlag("P", "Peak Compressor", "p", "dynamics", 0, 100, 86, src),
			numFlag("t", "Pitch Shift", "t", "pitch", -1200, 1200, 0, src),
			toggleFlag("e", "Stretch Mode", "e", "mode", src),
			toggleFlag("Me", "Force Stretch", "mef", "mode", src),
			toggleFlag("u", "Unmodified", "u", "mode", src),
		}, true

	case strings.Contains(stem, "hifisampler"):
		return []Descriptor{
			primaryNumFlag("g", "Gender", "gen", "timbre", -100, 100, 0, src),
			primaryNumFlag("Ht", "Tension", "ht", "timbre", -100, 100, 0, src),
			primaryNumFlag("Ho", "Openness", "ho", "timbre", -100, 100, 0, src),
			primaryNumFlag("Hb", "Breathiness", "hb", "breath", 0, 500, 100, src),
			primaryNumFlag("Hv", "Voicing", "hv", "breath", 0, 150, 100, src),
			numFlag("Hg", "Growl", "hg", "pitch", 0, 100, 0, src),
			phraseNumFlag("P", "Peak Compressor", "p", "dynamics", 0, 100, 86, src),
			numFlag("t", "Pitch Shift", "t", "pitch", -1200, 1200, 0, src),
			toggleFlag("He", "Mel Loop Mode", "he", "mode", src),
		}, true

	case strings.Contains(stem, "straycat"):
		return []Descriptor{
			primaryNumFlag("g", "Gender", "gen", "timbre", -100, 100, 0, src),
			primaryNumFlag("B", "Breathiness", "bre", "breath", 0, 100, 50, src),
			primaryNumFlag("Ht", "Tension", "ht", "timbre", -100, 100, 0, src),
			primaryNumFlag("Ho", "Openness", "ho", "timbre", -100, 100, 0, src),
			primaryNumFlag("Hv", "Voicing", "hv", "breath", 0, 150, 100, src),
			numFlag("Hg", "Growl", "hg", "pitch", 0, 100, 0, src),
			phraseNumFlag("P", "Peak Compressor", "p", "dynamics", 0, 100, 86, src),
			numFlag("t", "Pitch Shift", "t", "pitch", -1200, 1200, 0, src),
			toggleFlag("He", "Loop Mode", "he", "mode", src),
		}, true

	case strings.Contains(stem, "kuresampler"):
		return []Descriptor{
			primaryNumFlag("g", "Gender", "gen", "timbre", -100, 100, 0, src),
			primaryNumFlag("B", "Breathiness", "bre", "breath", 0, 100, 50, src),
			primaryNumFlag("eb", "End Breathiness", "eb", "breath", 0, 100, 0, src),
			primaryNumFlag("gw", "Growl", "gw", "pitch", 0, 500, 0, src),
			numFlag("vf", "Vocal Fry", "vf", "pitch", -500, 500, 0, src),
			numFlag("A", "Pitch Amplitude", "a", "dynamics", -100, 100, 0, src),
			phraseNumFlag("P", "Peak Compressor", "p", "dynamics", 0, 100, 86, src),
			numFlag("t", "Pitch Shift", "t", "pitch", -100, 100, 0, src),
			toggleFlag("e", "Stretch Mode", "e", "mode", src),
			toggleFlag("l", "Loop Mode", "l", "mode", src),
		}, true

	case strings.Contains(stem, "fresamp"):
		return []Descriptor{
			primaryNumFlag("g", "Gender", "gen", "timbre", -100, 100, 0, src),
			primaryNumFlag("B", "Breathiness", "bre", "breath", 0, 100, 50, src),
			primaryNumFlag("Y", "Brightness", "y", "timbre", 0, 100, 100, src),
			primaryNumFlag("H", "Lowpass", "h", "timbre", 0, 99, 0, src),
			primaryNumFlag("C", "Clearness", "c", "timbre", 0, 100, 0, src),
			numFlag("b", "Consonant Breathiness", "b", "breath", 0, 100, 0, src),
			numFlag("F", "Formant Filter", "f", "timbre", 0, 10, 3, src),
			numFlag("L", "Fixed Formant", "l", "timbre", 0, 20, 0, src),
			phraseNumFlag("P", "Peak Compressor", "p", "dynamics", 0, 100, 86, src),
			numFlag("t", "Pitch Shift", "t", "pitch", -1200, 1200, 0, src),
			toggleFlag("e", "Stretch Mode", "e", "mode", src),
			toggleFlag("W", "Robot", "w", "pitch", src),
		}, true

	case strings.Contains(stem, "tn_fnds"):
		return []Descriptor{
			primaryNumFlag("g", "Gender", "gen", "timbre", -100, 100, 0, src),
			primaryNumFlag("B", "Breathiness", "bre", "breath", 0, 100, 50, src),
			primaryNumFlag("O", "Strength", "o", "timbre", -100, 100, 0, src),
			phraseNumFlag("P", "Peak Compressor", "p", "dynamics", 0, 100, 86, src),
			numFlag("t", "Pitch Shift", "t", "pitch", -1200, 1200, 0, src),
			toggleFlag("e", "Stretch Mode", "e", "mode", src),
		}, true

	case strings.Contains(stem, "tips") || strings.Contains(stem, "doppeltler"):
		return []Descriptor{
			primaryNumFlag("g", "Gender", "gen", "timbre", -100, 100, 0, src),
			primaryNumFlag("B", "Breathiness", "bre", "breath", 0, 100, 50, src),
			phraseNumFlag("P", "Peak Compressor", "p", "dynamics", 0, 100, 86, src),
			numFlag("t", "Pitch Shift", "t", "pitch", -1200, 1200, 0, src),
		}, true

	case stem == "resampler" || strings.HasPrefix(stem, "resampler"):
		return []Descriptor{
			primaryNumFlag("g", "Gender", "gen", "timbre", -100, 100, 0, src),
			primaryNumFlag("B", "Breathiness", "bre", "breath", 0, 100, 50, src),
			primaryNumFlag("Y", "Brightness", "y", "timbre", 0, 100, 100, src),
			primaryNumFlag("H", "Lowpass", "h", "timbre", 0, 99, 0, src),
			primaryNumFlag("C", "Clearness", "c", "timbre", 0, 100, 0, src),
			numFlag("b", "Consonant Breathiness", "b", "breath", 0, 100, 0, src),
			numFlag("F", "Formant Filter", "f", "timbre", 0, 10, 3, src),
			numFlag("L", "Fixed Formant", "l", "timbre", 0, 20, 0, src),
			phraseNumFlag("P", "Peak Compressor", "p", "dynamics", 0, 100, 86, src),
			numFlag("t", "Pitch Shift", "t", "pitch", -1200, 1200, 0, src),
			toggleFlag("W", "Robot", "w", "pitch", src),
		}, true
	}
	return nil, false
}

func FallbackResamplerDescriptors() []Descriptor {
	const src = "fallback"
	return []Descriptor{
		primaryNumFlag("g", "Gender", "gen", "timbre", -100, 100, 0, src),
		primaryNumFlag("B", "Breathiness", "bre", "breath", 0, 100, 50, src),
		primaryNumFlag("H", "Lowpass", "h", "timbre", 0, 99, 0, src),
		phraseNumFlag("P", "Peak Compressor", "p", "dynamics", 0, 100, 86, src),
		numFlag("t", "Pitch Shift", "t", "pitch", -1200, 1200, 0, src),
	}
}
