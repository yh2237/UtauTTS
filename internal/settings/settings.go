// Package settingsは合成設定の既定値・範囲・表示・適用先を定義する。
package settings

import (
	"strings"

	"github.com/yh2237/UtauTTS/internal/modelstore"
)

type Option struct {
	Value string `json:"value"`
	Label string `json:"label,omitempty"`
}

type Setting struct {
	ID    string `json:"id"`
	Type  string `json:"type"` // integer, number, boolean, enum, string
	Group string `json:"group,omitempty"`
	// Defaultはnumber・integerならfloat64、booleanならbool、enum・stringならstring。
	Default   any      `json:"default,omitempty"`
	Min       *float64 `json:"min,omitempty"`
	Max       *float64 `json:"max,omitempty"`
	Step      *float64 `json:"step,omitempty"`
	Label     string   `json:"label,omitempty"`
	Options   []Option `json:"options,omitempty"`
	Renderers []string `json:"renderers,omitempty"`
	// Languagesは設定が効く言語（正規化済みの言語コード）。空は全言語。
	Languages []string `json:"languages,omitempty"`
	// Hiddenは設定の一覧（GUIの設定画面、/api/settings）に出さない設定。
	Hidden bool `json:"-"`
}

func value(v float64) *float64 { return &v }

const defaultRenderer = "world"

const (
	MinMoraDurationMS        = 20
	MaxMoraDurationMS        = 1000
	MaxPauseDurationMS       = 3000
	MaxLeadingPreutteranceMS = 300
	MaxIntonationStrength    = 8.0
	MaxCorrectionStrength    = 8
	MaxReleaseMS             = 1000
)

// Tableは設定の定義。順序はGUIの表示順。
var Table = []Setting{
	{ID: "mora_duration_ms", Type: "integer", Group: "timing", Default: 120.0, Min: value(MinMoraDurationMS), Max: value(MaxMoraDurationMS), Label: "settings.defaultMoraDuration"},
	{ID: "pause_duration_ms", Type: "integer", Group: "timing", Default: 180.0, Min: value(0), Max: value(MaxPauseDurationMS), Label: "settings.defaultPauseDuration"},
	{ID: "leading_preutterance_ms", Type: "integer", Group: "timing", Default: 0.0, Min: value(0), Max: value(MaxLeadingPreutteranceMS), Label: "settings.defaultLeadingPreutterance"},
	{ID: "intonation_strength", Type: "number", Group: "prosody", Default: 4.0, Min: value(0), Max: value(MaxIntonationStrength), Step: value(0.01), Label: "settings.defaultIntonation"},
	{ID: "boundary_tone", Type: "boolean", Group: "correction", Default: true, Label: "settings.boundaryTone", Languages: []string{"ja"}},
	{ID: "stretch_adapt", Type: "boolean", Group: "correction", Default: true, Label: "settings.stretchAdapt", Renderers: []string{"world"}, Languages: []string{"ja"}},
	{ID: "pause_context", Type: "boolean", Group: "correction", Default: true, Label: "settings.pauseContext"},
	{ID: "timing_warp", Type: "boolean", Group: "correction", Default: true, Label: "settings.timingWarp", Renderers: []string{"world"}, Languages: []string{"ja"}},
	{ID: "pronunciation_correction", Type: "boolean", Group: "correction", Default: true, Label: "settings.pronunciationCorrection", Renderers: []string{"world"}, Languages: modelstore.Languages(modelstore.KindAcoustic)},
	{ID: "microprosody", Type: "boolean", Group: "prosody", Default: true, Label: "settings.microprosody", Renderers: []string{"world"}, Languages: []string{"ja"}},
	// GUIに出さない設定。強度の0は既定1.0として扱う。
	{ID: "context_duration", Type: "boolean", Default: false, Hidden: true, Languages: []string{"ja"}},
	{ID: "context_duration_strength", Type: "number", Default: 1.0, Hidden: true, Languages: []string{"ja"}},
	{ID: "boundary_tone_strength", Type: "number", Default: 1.0, Hidden: true, Languages: []string{"ja"}},
	{ID: "stretch_adapt_strength", Type: "number", Default: 1.0, Hidden: true, Renderers: []string{"world"}, Languages: []string{"ja"}},
	{ID: "pause_context_strength", Type: "number", Default: 1.0, Hidden: true},
}

func Lookup(id string) (Setting, bool) {
	for _, setting := range Table {
		if setting.ID == id {
			return setting, true
		}
	}
	return Setting{}, false
}

func mustLookup(id string) Setting {
	setting, ok := Lookup(id)
	if !ok {
		panic("unknown setting " + id)
	}
	return setting
}

// Boolはboolean設定の既定値。
func Bool(id string) bool { return mustLookup(id).Default.(bool) }

// Numberはnumber・integer設定の既定値。
func Number(id string) float64 { return mustLookup(id).Default.(float64) }

// AppliesToLanguageは設定が言語（正規化済み）に効くかを返す。
func (setting Setting) AppliesToLanguage(language string) bool {
	if len(setting.Languages) == 0 {
		return true
	}
	for _, candidate := range setting.Languages {
		if candidate == language {
			return true
		}
	}
	return false
}

// NormalizeRendererはレンダラーIDを小文字・トリムにそろえ、空は既定のworldにする。
func NormalizeRenderer(renderer string) string {
	normalized := strings.ToLower(strings.TrimSpace(renderer))
	if normalized == "" {
		return defaultRenderer
	}
	return normalized
}

func (setting Setting) AppliesToRenderer(renderer string) bool {
	if len(setting.Renderers) == 0 {
		return true
	}
	renderer = NormalizeRenderer(renderer)
	for _, candidate := range setting.Renderers {
		if NormalizeRenderer(candidate) == renderer {
			return true
		}
	}
	return false
}

func (setting Setting) AppliesTo(renderer, language string) bool {
	return setting.AppliesToRenderer(renderer) && setting.AppliesToLanguage(language)
}

// Visibleは、GUIに出す設定を表示順に返す。
func Visible() []Setting {
	var result []Setting
	for _, setting := range Table {
		if !setting.Hidden {
			result = append(result, setting)
		}
	}
	return result
}
