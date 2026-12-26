package tts

import (
	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/phonetics"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/render"
)

// 母音開始を基準としたテンプレートの始点(ms)。点は10ms間隔。
const microprosodyStartMS = -20.0

// つくよみちゃんコーパスとみんなで作るJSUT BASIC5000_0001-0600から測定したF0補正(cent)。
// MFA整列・WORLD 5ms、150ms移動中央値からの残差を平均し、母音連続の平均を引いた値。
var microprosodyTemplates = map[string][]float64{
	"voiceless_stop":      {-7, 52, 62, 37, 12, -1, -8},
	"voiceless_fricative": {-28, -1, 21, 21, 3, -11, -10},
	"voiced_stop":         {31, 50, 25, 1, -8, -10, -8},
	"voiced_fricative":    {13, 32, 36, 19, 3, -1, -4},
	"nasal":               {-7, 2, 2, -2, -4, -6, -8},
	"liquid_glide":        {2, 13, 7, 0, -5, -5, -3},
}

func microprosodyClass(consonant string) string {
	sound := linguistics.ConsonantSound(linguistics.LanguageJapanese, consonant)
	manner := phonetics.MannerOf(sound)
	switch {
	case manner == phonetics.NotConsonant:
		return ""
	case manner == phonetics.Nasal:
		return "nasal"
	case phonetics.IsSonorant(sound), consonant == "v":
		return "liquid_glide"
	case manner == phonetics.Stop && phonetics.IsVoiced(sound):
		return "voiced_stop"
	case manner == phonetics.Stop:
		return "voiceless_stop"
	case phonetics.IsVoiced(sound):
		return "voiced_fricative"
	}
	return "voiceless_fricative"
}

func (japaneseProfile) PitchDetails(cfg Config, synthesisPlan *plan.Plan) []render.PitchDetail {
	if !cfg.Microprosody {
		return nil
	}
	var details []render.PitchDetail
	for _, unit := range synthesisPlan.Units {
		if unit.Role != "mora" || unit.Silent {
			continue
		}
		if template := microprosodyTemplates[microprosodyClass(linguistics.ConsonantOf(unit.Mora))]; template != nil {
			details = append(details, render.PitchDetail{StartMS: unit.NoteStartMS + microprosodyStartMS, Cents: template})
		}
	}
	return details
}
