package synth

import (
	"context"
	"math"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/openutau"
	"github.com/yh2237/UtauTTS/internal/phoneprosody"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/render/base"
	"github.com/yh2237/UtauTTS/internal/tts"
)

// USTXFromSynthesisは、合成した1発話からUSTXを作る。
func USTXFromSynthesis(resolved ResolvedRequest, result *Result) ([]byte, error) {
	cfg := resolved.Config
	project := projectFromPlan(cfg, result.Plan)
	var opts openutau.ExportOptions
	if rendition := renditionFromResult(result.Result); rendition != nil && len(rendition.Morae) == len(project.Utterances[0].AnalysisCache.Morae) {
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
		rendition := renditionFromResult(result.Result)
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
		Renditions: renditions,
		Curves:     s.completeProject(ctx, project, renditions),
	})
}

func renditionFromResult(result *tts.Result) *openutau.Rendition {
	if result == nil || result.Plan == nil || result.RenderReport == nil || result.RenderReport.TargetF0 == nil {
		return nil
	}
	target := result.RenderReport.TargetF0
	if target.FrameMS <= 0 || len(target.Hz) == 0 || len(result.MoraDurationsMS) != len(result.MoraPositionsMS) {
		return nil
	}
	rendition := &openutau.Rendition{

		Pitch: openutau.Contour{StartMS: target.StartMS, FrameMS: target.FrameMS, Cents: make([]float64, len(target.Hz))},
		Morae: make([]openutau.RenditionMora, len(result.MoraDurationsMS)),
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
	for _, unit := range result.Plan.Units {
		if unit.Silent || unit.Role != "mora" || unit.Position < 0 || unit.Position >= len(rendition.Morae) {
			continue
		}
		mora := &rendition.Morae[unit.Position]
		volume := base.EffectiveVolumePercent(unit, result.Plan.CVVCTransitionGain)
		volume = math.Round(volume*1000) / 1000
		if math.Abs(volume-100) > 1e-9 {
			mora.Volume = &volume
		}
	}
	return rendition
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
		needsCurve := utterance.ApplyPitch && utterance.Intonation > 0 && utterance.ModelID != "" && len(utterance.AutomaticFramePitch) == 0
		if !needsAnalysis && !needsCurve {
			continue
		}
		language := utterance.Language
		if language == "" {
			language = linguistics.LanguageJapanese
		}
		// 曲線は波形合成の抑揚モデルで作るため、発話の方式によらず波形合成で予測する。
		request := DefaultRequest()
		request.Text = utterance.Text
		request.Kana = utterance.AnalysisCache.Reading
		request.Language = language
		request.Phonemizer = utterance.Phonemizer
		request.Method = MethodWaveformSynthesis
		request.ModelID = utterance.ModelID
		request.MoraDurationMS = utterance.MoraDurationMS
		request.PauseDurationMS = utterance.PauseDurationMS
		request.MoraDurationsMS = utterance.MoraDurationsMS
		request.IntonationStrength = utterance.Intonation
		request.ApplyPitch = needsCurve
		preview, err := s.PredictProsodyContext(ctx, request)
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
	if cfg.ProsodyModelPath == "" && !phoneprosody.Supports(cfg.Language) || !cfg.ApplyPitch || cfg.IntonationStrength <= 0 {
		return curves
	}
	preview, err := tts.PredictProsody(cfg)
	if err != nil || preview == nil || preview.FramePitchCurve == nil {
		return curves
	}
	curves[0] = openutau.FrameCurve{FrameMS: preview.FramePitchCurve.FrameMS, Cents: preview.FramePitchCurve.Cents}
	return curves
}

func projectFromPlan(cfg tts.Config, p *plan.Plan) *openutau.UtauTTSProject {

	utterance := openutau.UtauTTSUtterance{
		Text:            cfg.Text,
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
		if unit.Silent || unit.Role == "transition" || unit.Role == "ending" || unit.Position < 0 || unit.Position >= count {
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
	if len(p.Morae) > 0 {
		return projectMorae(p.Morae)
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
