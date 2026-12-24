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

// ignoredFieldDiagnosticsは、方式に合わない直下の入力項目を黙って捨てずに知らせる。
func ignoredFieldDiagnostics(request Request, cfg *tts.Config) []render.RenderDiagnostic {
	var diagnostics []render.RenderDiagnostic
	warn := func(field string) {
		diagnostics = append(diagnostics, render.RenderDiagnostic{
			Severity: "warning", Code: "setting-ignored",
			Message: fmt.Sprintf("setting %q does not apply to method %q and was ignored", field, cfg.Method),
		})
	}
	warnTarget := func(field, target, value string) {
		diagnostics = append(diagnostics, render.RenderDiagnostic{
			Severity: "warning", Code: "setting-ignored",
			Message: fmt.Sprintf("setting %q does not apply to %s %q and was ignored", field, target, value),
		})
	}
	fromSettings := func(id string) bool {
		_, ok := request.Settings[id]
		return ok
	}
	switch cfg.Method {
	case tts.MethodReferenceMatching:
		for _, field := range []struct {
			id   string
			used bool
		}{
			{"boundary_tone", request.BoundaryTone},
			{"stretch_adapt", request.StretchAdapt},
			{"pause_context", request.PauseContext},
			{"context_duration", request.ContextDuration},
			{"timing_warp", request.World.TimingWarp != nil && *request.World.TimingWarp},
			{"microprosody", request.World.Microprosody != nil && *request.World.Microprosody},
			{"pronunciation_correction", request.World.PronunciationCorrection != nil && *request.World.PronunciationCorrection},
			{"pause_duration_ms", request.PauseDurationMS != 0 && request.PauseDurationMS != DefaultPauseDurationMS},
			{"leading_preutterance_ms", request.LeadingPreutteranceMS != 0},
			{"release_ms", request.ReleaseMS != 0 || request.ReleaseSet},
			{"renderer", strings.TrimSpace(request.Renderer) != ""},
			{"resampler", strings.TrimSpace(request.Resampler) != ""},
			{"wavtool", strings.TrimSpace(request.Wavtool) != ""},
			{"flags", strings.TrimSpace(request.Flags) != ""},
			{"pitch_curve", request.PitchCurve != nil},
		} {
			if field.used && !fromSettings(field.id) {
				warn(field.id)
			}
		}
	case tts.MethodWaveformSynthesis:
		for _, field := range []struct {
			id   string
			used bool
		}{
			{"consonant_ms", len(request.ConsonantMS) > 0},
			{"vowel_ms", len(request.VowelMS) > 0},
			{"phone_weights", len(request.PhoneWeights) > 0},
		} {
			if field.used {
				warn(field.id)
			}
		}
		if request.StretchAdapt && !fromSettings("stretch_adapt") {
			renderer := settings.NormalizeRenderer(cfg.Renderer)
			language := linguistics.NormalizeLanguage(cfg.Language)
			if renderer != render.RendererWorld {
				warnTarget("stretch_adapt", "renderer", renderer)
			} else if language != linguistics.LanguageJapanese {
				warnTarget("stretch_adapt", "language", language)
			}
		}
	}
	return diagnostics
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
		if !setting.AppliesToMethod(cfg.Method) {
			ignore(fmt.Sprintf("setting %q does not apply to method %q and was ignored", id, cfg.Method))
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
