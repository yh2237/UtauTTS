package synth

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/render"
	"github.com/yh2237/UtauTTS/internal/settings"
	"github.com/yh2237/UtauTTS/internal/tts"
)

// settingTargetは、設定の値を読む型付きの入力と、入れる先の合成の設定。
// IDと型・既定値・範囲はinternal/settingsの表で決める。表のIDはすべてここにもある。
type settingTarget struct {
	typed func(request Request) any
	apply func(value any, cfg *tts.Config)
}

var settingTargets = map[string]settingTarget{
	"mora_duration_ms": number(func(r Request) float64 { return r.MoraDurationMS },
		func(value float64, cfg *tts.Config) { cfg.MoraDurationMS = value }),
	"pause_duration_ms": number(func(r Request) float64 { return r.PauseDurationMS },
		func(value float64, cfg *tts.Config) { cfg.PauseDurationMS = value }),
	"leading_preutterance_ms": number(func(r Request) float64 { return r.LeadingPreutteranceMS },
		func(value float64, cfg *tts.Config) { cfg.LeadingPreutteranceMS = value }),
	"intonation_strength": number(func(r Request) float64 { return r.IntonationStrength },
		func(value float64, cfg *tts.Config) { cfg.IntonationStrength = value }),
	"context_duration": boolean(func(r Request) bool { return r.ContextDuration },
		func(value bool, cfg *tts.Config) { cfg.ContextDuration = value }),
	"context_duration_strength": number(func(r Request) float64 { return r.ContextDurationStrength },
		func(value float64, cfg *tts.Config) { cfg.ContextDurationStrength = value }),
	"boundary_tone": boolean(func(r Request) bool { return r.BoundaryTone },
		func(value bool, cfg *tts.Config) { cfg.BoundaryTone = value }),
	"boundary_tone_strength": number(func(r Request) float64 { return r.BoundaryToneStrength },
		func(value float64, cfg *tts.Config) { cfg.BoundaryToneStrength = value }),
	"stretch_adapt": boolean(func(r Request) bool { return r.StretchAdapt },
		func(value bool, cfg *tts.Config) { cfg.StretchAdapt = value }),
	"stretch_adapt_strength": number(func(r Request) float64 { return r.StretchAdaptStrength },
		func(value float64, cfg *tts.Config) { cfg.StretchAdaptStrength = value }),
	"pause_context": boolean(func(r Request) bool { return r.PauseContext },
		func(value bool, cfg *tts.Config) { cfg.PauseContext = value }),
	"pause_context_strength": number(func(r Request) float64 { return r.PauseContextStrength },
		func(value float64, cfg *tts.Config) { cfg.PauseContextStrength = value }),
	"timing_warp": boolean(func(r Request) bool { return r.World.timingWarp() },
		func(value bool, cfg *tts.Config) { cfg.TimingWarp = value }),
	"microprosody": boolean(func(r Request) bool { return r.World.microprosody() },
		func(value bool, cfg *tts.Config) { cfg.Microprosody = value }),
	"pronunciation_correction": boolean(func(r Request) bool { return r.World.pronunciationCorrection() },
		func(value bool, cfg *tts.Config) { cfg.PronunciationCorrection = value }),
}

func number(typed func(Request) float64, apply func(float64, *tts.Config)) settingTarget {
	return settingTarget{
		typed: func(request Request) any { return typed(request) },
		apply: func(value any, cfg *tts.Config) { apply(value.(float64), cfg) },
	}
}

func boolean(typed func(Request) bool, apply func(bool, *tts.Config)) settingTarget {
	return settingTarget{
		typed: func(request Request) any { return typed(request) },
		apply: func(value any, cfg *tts.Config) { apply(value.(bool), cfg) },
	}
}

// 優先順はsettings、型付き設定。使わなかった値は診断で返す。
func resolveSettings(request Request, cfg *tts.Config) []render.RenderDiagnostic {
	for _, setting := range settings.Table {
		target := settingTargets[setting.ID]
		target.apply(target.typed(request), cfg)
	}
	diagnostics := applySettingsMap(request.Settings, cfg)
	return append(diagnostics, ignoredFieldDiagnostics(request, cfg)...)
}

func ignoredFieldDiagnostics(request Request, cfg *tts.Config) []render.RenderDiagnostic {
	if _, fromSettings := request.Settings["stretch_adapt"]; !request.StretchAdapt || fromSettings {
		return nil
	}
	ignored := func(target, value string) []render.RenderDiagnostic {
		return []render.RenderDiagnostic{{
			Severity: "warning", Code: "setting-ignored",
			Message: fmt.Sprintf("setting %q does not apply to %s %q and was ignored", "stretch_adapt", target, value),
		}}
	}
	if renderer := settings.NormalizeRenderer(cfg.Renderer); renderer != render.RendererWorld {
		return ignored("renderer", renderer)
	}
	if language := linguistics.NormalizeLanguage(cfg.Language); language != linguistics.LanguageJapanese {
		return ignored("language", language)
	}
	return nil
}

// 未知のID、型の合わない値、範囲外の値は使わず、診断を返す。
func applySettingsMap(values map[string]json.RawMessage, cfg *tts.Config) []render.RenderDiagnostic {
	var diagnostics []render.RenderDiagnostic
	ignore := func(message string) {
		diagnostics = append(diagnostics, render.RenderDiagnostic{Severity: "warning", Code: "setting-ignored", Message: message})
	}
	language := linguistics.NormalizeLanguage(cfg.Language)
	renderer := settings.NormalizeRenderer(cfg.Renderer)
	for _, id := range slices.Sorted(maps.Keys(values)) {
		setting, known := settings.Lookup(id)
		if !known {
			ignore(fmt.Sprintf("unknown setting %q was ignored", id))
			continue
		}
		raw := values[id]
		if strings.TrimSpace(string(raw)) == "null" {
			ignore(fmt.Sprintf("setting %q expects %s", id, setting.Type))
			continue
		}
		value, err := setting.Decode(raw)
		if err != nil {
			ignore(err.Error())
			continue
		}
		if !setting.AppliesToRenderer(cfg.Renderer) {
			ignore(fmt.Sprintf("setting %q does not apply to renderer %q and was ignored", id, renderer))
			continue
		}
		if !setting.AppliesToLanguage(language) {
			ignore(fmt.Sprintf("setting %q does not apply to language %q and was ignored", id, language))
			continue
		}
		settingTargets[id].apply(value, cfg)
	}
	return diagnostics
}
