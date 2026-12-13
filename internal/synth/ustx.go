package synth

import (
	"context"
	"math"
	"path/filepath"
	"strings"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/openutau"
	"github.com/yh2237/UtauTTS/internal/oto"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/render"
	"github.com/yh2237/UtauTTS/internal/render/flags"
	"github.com/yh2237/UtauTTS/internal/tts"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

// USTXFromSynthesisは、合成した1発話からUSTXを作る。
func USTXFromSynthesis(resolved ResolvedRequest, result *Result, voicebankID string) ([]byte, error) {
	cfg := resolved.Config
	project := projectFromPlan(cfg, result.Plan, voicebankID)
	opts := openutau.ExportOptions{
		FlagDescriptors: func(renderer, resampler string) []render.FlagDescriptor {
			return render.FlagDescriptors(render.Config{
				RenderSettings: render.RenderSettings{Renderer: renderer, Resampler: resampler},
				Renderers:      cfg.Renderers,
				Classic:        cfg.Classic,
			})
		},
	}
	if rendition := renditionFromResult(result.Result, cfg.UnitOverrides); rendition != nil && len(rendition.Morae) == len(project.Utterances[0].AnalysisCache.Morae) {
		opts.Renditions = []*openutau.Rendition{rendition}
	} else {
		opts.Curves = synthesisCurves(cfg)
	}
	return openutau.ExportUSTX(project, opts)
}

// ExportUSTXは、GUIのプロジェクトからUSTXを作る。requestsは発話と同じ順の合成の要求。
// 波形合成の発話は合成し直し、実際に使った音高と時刻で書き出す。
func (s *Service) ExportUSTX(ctx context.Context, project *openutau.UtauTTSProject, requests []Request) ([]byte, error) {
	renditions := make([]*openutau.Rendition, len(project.Utterances))
	for index := range project.Utterances {
		if index >= len(requests) || requests[index].Method != tts.MethodWaveformSynthesis {
			continue
		}
		request := requests[index].Normalized()
		if request.Text == "" && request.Reading == "" {
			continue
		}
		result, err := s.SynthesizeContext(ctx, request)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			continue
		}
		rendition := renditionFromResult(result.Result, request.UnitOverrides)
		if rendition == nil {
			continue
		}
		morae := planMorae(result.Plan)
		if len(morae) != len(rendition.Morae) {
			continue
		}
		project.Utterances[index].AnalysisCache = openutau.UtauTTSAnalysisCache{Reading: result.Plan.Reading, Morae: morae}
		renditions[index] = rendition
	}
	return openutau.ExportUSTX(project, openutau.ExportOptions{
		Renditions:      renditions,
		Curves:          s.completeProject(ctx, project, renditions),
		FlagDescriptors: s.FlagDescriptors,
	})
}

const (
	openUtauVCVPhonemizer  = "OpenUtau.Plugin.Builtin.JapaneseVCVPhonemizer"
	openUtauCVVCPhonemizer = "OpenUtau.Plugin.Builtin.JapaneseCVVCPhonemizer"
)

func renditionFromResult(result *tts.Result, overrides []plan.UnitOverride) *openutau.Rendition {
	if result == nil || result.Plan == nil || result.RenderReport == nil || result.RenderReport.TargetF0 == nil {
		return nil
	}
	target := result.RenderReport.TargetF0
	if target.FrameMS <= 0 || len(target.Hz) == 0 || len(result.MoraDurationsMS) != len(result.MoraPositionsMS) {
		return nil
	}
	rendition := &openutau.Rendition{
		Phonemizer: ustxPhonemizer(result.Plan, result.Voicebank),
		Pitch:      openutau.Contour{StartMS: target.StartMS, FrameMS: target.FrameMS, Cents: make([]float64, len(target.Hz))},
		Morae:      make([]openutau.RenditionMora, len(result.MoraDurationsMS)),
	}
	previous := 6000.0
	for index, hz := range target.Hz {
		if hz > 0 {
			previous = 6900 + 1200*math.Log2(hz/440)
		}
		rendition.Pitch.Cents[index] = previous
	}
	for index, duration := range result.MoraDurationsMS {
		// MoraPositionsMSはモーラの中央の時刻。
		rendition.Morae[index] = openutau.RenditionMora{StartMS: result.MoraPositionsMS[index] - duration/2, DurationMS: duration}
	}
	for unitIndex, unit := range result.Plan.Units {
		if unit.Silent || unit.Role != "mora" || unit.Position < 0 || unit.Position >= len(rendition.Morae) {
			continue
		}
		mora := &rendition.Morae[unit.Position]
		if unit.ResamplerVolumeOverride {
			volume := float64(unit.ResamplerVolume)
			mora.Volume = &volume
		}
		override, ok := moraUnitOverride(overrides, unitIndex, unit.Position)
		if !ok {
			continue
		}
		entry, ok := otoEntry(result.Voicebank, unit)
		if !ok {
			continue
		}
		if override.PreutteranceMS != nil {
			delta := *override.PreutteranceMS - entry.Preutterance
			mora.PreutterDelta = &delta
		}
		if override.OverlapMS != nil {
			delta := *override.OverlapMS - entry.Overlap
			mora.OverlapDelta = &delta
		}
	}
	return rendition
}

func moraUnitOverride(overrides []plan.UnitOverride, unitIndex, position int) (plan.UnitOverride, bool) {
	for _, override := range overrides {
		if override.Position == nil {
			if override.Index == unitIndex {
				return override, true
			}
			continue
		}
		if *override.Position == position && override.TargetRole() == "mora" && override.Ordinal == 0 {
			return override, true
		}
	}
	return plan.UnitOverride{}, false
}

func otoEntry(bank *voicebank.Bank, unit plan.Unit) (oto.Entry, bool) {
	if bank == nil {
		return oto.Entry{}, false
	}
	for _, entry := range bank.Entries[unit.Alias] {
		if entry.OtoPath == unit.OtoPath && entry.Line == unit.OtoLine {
			return entry, true
		}
	}
	return oto.Entry{}, false
}

// ustxPhonemizerは、OpenUtauで同じ種類の原音を選ぶ音素化を返す。
func ustxPhonemizer(p *plan.Plan, bank *voicebank.Bank) string {
	if p.Language != "" && p.Language != linguistics.LanguageJapanese {
		return ""
	}
	if bank != nil && strings.Contains(strings.ToLower(bank.DefaultPhonemizer), "japanese") {
		return bank.DefaultPhonemizer
	}
	vcv, transitions := 0, 0
	for _, unit := range p.Units {
		switch {
		case unit.Silent:
		case unit.Role == "transition":
			transitions++
		case unit.Role == "mora" && voicebank.IsContextVCVAlias(unit.Alias):
			vcv++
		}
	}
	switch {
	case vcv > 0:
		return openUtauVCVPhonemizer
	case transitions > 0:
		return openUtauCVVCPhonemizer
	}
	return ""
}

// completeProjectは、読みのない発話に解析結果を入れ、抑揚の曲線を返す。
// 曲線を作れない発話はnilのままにし、書き出し側でモーラごとの値を使う。
func (s *Service) completeProject(ctx context.Context, project *openutau.UtauTTSProject, renditions []*openutau.Rendition) []openutau.FrameCurve {
	curves := make([]openutau.FrameCurve, len(project.Utterances))
	for index := range project.Utterances {
		utterance := &project.Utterances[index]
		if renditions[index] != nil || utterance.Method == MethodReferenceMatching || (utterance.Text == "" && utterance.AnalysisCache.Reading == "") {
			continue
		}
		needsAnalysis := len(utterance.AnalysisCache.Morae) == 0
		needsCurve := utterance.ModelID != "" && len(utterance.AutomaticFramePitch) == 0
		if !needsAnalysis && !needsCurve {
			continue
		}
		strength := utterance.Intonation
		if strength <= 0 {
			strength = 1
		}
		language := utterance.Language
		if language == "" {
			language = linguistics.LanguageJapanese
		}
		// 曲線は波形合成の抑揚モデルで作るため、発話の方式によらず波形合成で予測する。
		preview, err := s.PredictProsodyContext(ctx, Request{
			Text:               utterance.Text,
			Kana:               utterance.AnalysisCache.Reading,
			Language:           language,
			Phonemizer:         utterance.Phonemizer,
			Method:             MethodWaveformSynthesis,
			ModelID:            utterance.ModelID,
			MoraDurationMS:     utterance.MoraDurationMS,
			PauseDurationMS:    utterance.PauseDurationMS,
			MoraDurationsMS:    utterance.MoraDurationsMS,
			IntonationStrength: strength,
			ApplyPitch:         true,
		})
		if err != nil || preview == nil {
			continue
		}
		if needsAnalysis {
			utterance.AnalysisCache.Reading = preview.Reading
			utterance.AnalysisCache.Morae = projectMorae(preview.Morae)
		}
		if preview.FramePitchCurve != nil {
			curves[index] = openutau.FrameCurve{FrameMS: preview.FramePitchCurve.FrameMS, Cents: preview.FramePitchCurve.Cents}
		}
	}
	return curves
}

func synthesisCurves(cfg tts.Config) []openutau.FrameCurve {
	curves := make([]openutau.FrameCurve, 1)
	if cfg.ProsodyModelPath == "" {
		return curves
	}
	cfg.ApplyPitch = true
	if cfg.IntonationStrength <= 0 {
		cfg.IntonationStrength = 1
	}
	preview, err := tts.PredictProsody(cfg)
	if err != nil || preview == nil || preview.FramePitchCurve == nil {
		return curves
	}
	curves[0] = openutau.FrameCurve{FrameMS: preview.FramePitchCurve.FrameMS, Cents: preview.FramePitchCurve.Cents}
	return curves
}

func projectFromPlan(cfg tts.Config, p *plan.Plan, voicebankID string) *openutau.UtauTTSProject {
	descriptors := render.FlagDescriptors(render.Config{RenderSettings: cfg.RenderSettings, Renderers: cfg.Renderers, Classic: cfg.Classic})
	utterance := openutau.UtauTTSUtterance{
		Text:            cfg.Text,
		VoicebankID:     voicebankID,
		Renderer:        cfg.Renderer,
		Resampler:       toolName(cfg.Resampler, cfg.Classic.ResamplerPath),
		Wavtool:         toolName(cfg.Wavtool, cfg.Classic.WavtoolPath),
		FlagEntries:     flags.ParseWithDescriptors(cfg.Flags, descriptors).Entries,
		Tone:            p.Tone,
		MoraDurationMS:  cfg.MoraDurationMS,
		PauseDurationMS: cfg.PauseDurationMS,
		ApplyPitch:      cfg.ApplyPitch,
		Intonation:      cfg.IntonationStrength,
		AnalysisCache: openutau.UtauTTSAnalysisCache{
			Reading: p.Reading,
			Morae:   planMorae(p),
		},
	}
	count := len(utterance.AnalysisCache.Morae)
	// フレームの曲線がないときに使う、モーラごとの音高。
	cents := make([]float64, count)
	durationsMS := make([]float64, count)
	positionsMS := make([]float64, count)
	for _, unit := range p.Units {
		if unit.Silent || unit.Role == "transition" || unit.Position < 0 || unit.Position >= count {
			continue
		}
		factor := unit.PitchFactor
		if factor <= 0 {
			factor = 1
		}
		cents[unit.Position] = 1200 * math.Log2(factor)
		positionsMS[unit.Position] = unit.NoteStartMS
		if unit.DurationMS > 0 {
			durationsMS[unit.Position] = unit.DurationMS
		}
		if unit.Flags != "" {
			position := unit.Position
			utterance.PhonemeOverrides = append(utterance.PhonemeOverrides, openutau.UtauTTSPhonemeOverride{
				Position:    &position,
				Role:        unit.Role,
				FlagEntries: flags.ParseWithDescriptors(unit.Flags, descriptors).Entries,
			})
		}
	}
	utterance.AutomaticPitchPoints = cents
	utterance.AutomaticMoraDurMS = durationsMS
	utterance.AutomaticMoraPosMS = positionsMS
	return &openutau.UtauTTSProject{
		Format:        "utautts-project",
		FormatVersion: 5,
		Utterances:    []openutau.UtauTTSUtterance{utterance},
	}
}

// planMoraeは、長音の母音を保つため計画と同じ方法で読みを解析し直す。
func planMorae(p *plan.Plan) []openutau.UtauTTSMora {
	if morae, err := linguistics.ParseKana(p.Reading); err == nil && len(morae) > 0 {
		return projectMorae(morae)
	}
	// 解析できなければ計画のユニットから戻す。母音は分からない。
	var fallback []openutau.UtauTTSMora
	seen := make(map[int]bool)
	for _, unit := range p.Units {
		if seen[unit.Position] {
			continue
		}
		seen[unit.Position] = true
		if unit.Silent {
			fallback = append(fallback, openutau.UtauTTSMora{Position: unit.Position, Pause: true})
			continue
		}
		fallback = append(fallback, openutau.UtauTTSMora{Position: unit.Position, Mora: unit.Mora})
	}
	return fallback
}

func projectMorae(morae []linguistics.Mora) []openutau.UtauTTSMora {
	result := make([]openutau.UtauTTSMora, len(morae))
	for index, mora := range morae {
		result[index] = openutau.UtauTTSMora{
			Position: index, Mora: mora.Text, Pause: mora.Pause,
			Consonant: mora.Consonant, Vowel: mora.Vowel,
		}
	}
	return result
}

func toolName(id, path string) string {
	if id != "" || path == "" {
		return id
	}
	return filepath.Base(path)
}
