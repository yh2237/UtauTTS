package flags

import (
	"slices"
	"strings"
)

const (
	ScopeFrame  = "frame"
	ScopePhrase = "phrase"
)

type Descriptor struct {
	SkipOutputIfDefault bool     `json:"skip_output_if_default,omitempty"`
	Flag                string   `json:"flag"`
	Name                string   `json:"name"`
	Abbr                string   `json:"abbr,omitempty"`
	Group               string   `json:"group,omitempty"`
	Type                string   `json:"type"` // numerical, toggle, options
	Min                 float64  `json:"min"`
	Max                 float64  `json:"max"`
	Default             float64  `json:"default"`
	Options             []string `json:"options,omitempty"`
	Aliases             []string `json:"aliases,omitempty"`
	Scope               string   `json:"scope,omitempty"` // frame (既定), phrase
	IsPrimary           bool     `json:"primary,omitempty"`
	Source              string   `json:"source,omitempty"` // builtin, manifest, profile, moreconfig, fallback
}

func Numerical(flag, name, abbr, group string, minV, maxV, defV float64, source string) Descriptor {
	return Descriptor{
		Flag: flag, Name: name, Abbr: abbr, Group: group,
		Type: "numerical", Min: minV, Max: maxV, Default: defV, Scope: ScopeFrame, Source: source,
	}
}

func Toggle(flag, name, abbr, group, source string) Descriptor {
	return Descriptor{
		Flag: flag, Name: name, Abbr: abbr, Group: group,
		Type: "toggle", Scope: ScopeFrame, Source: source,
	}
}

// Primaryは画面で先に出す定義にする。
func (d Descriptor) Primary() Descriptor {
	d.IsPrimary = true
	return d
}

// Phraseは発話全体にだけ効く定義にする。ユニットごとには変えられない。
func (d Descriptor) Phrase() Descriptor {
	d.Scope = ScopePhrase
	return d
}

func (d Descriptor) WithAliases(aliases ...string) Descriptor {
	d.Aliases = aliases
	return d
}

// Keysはフラグ名と別名。選択肢の定義では、選択肢に書かれたフラグ名（e・Eなど）も含む。
func (d Descriptor) Keys() []string {
	keys := append([]string{d.Flag}, d.Aliases...)
	if d.Type != "options" {
		return keys
	}
	for _, option := range d.Options {
		if key := OptionKey(option); key != "" && !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}
	return keys
}

// OptionKeyは選択肢の文字列からフラグ名を取り出す（"E"→"E"、"X1"→"X"）。数字だけの選択肢は空を返す。
func OptionKey(option string) string {
	option = strings.TrimSpace(option)
	end := len(option)
	for end > 0 && isDigit(option[end-1]) {
		end--
	}
	if end > 0 && end < len(option) && (option[end-1] == '+' || option[end-1] == '-') {
		end--
	}
	return option[:end]
}
