package native

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"

	"github.com/yh2237/UtauTTS/internal/entryinput"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/synth"
)

// synthesizeRequest adds the native output path to the shared request fields.
type synthesizeRequest struct {
	entryinput.JSONRequest
	OutputPath string `json:"output_path"`
}

func decodeSynthesizeRequest(data []byte) (synthesizeRequest, error) {
	var request synthesizeRequest
	if err := entryinput.DecodeRequestLenient(data, &request.JSONRequest); err != nil {
		return synthesizeRequest{}, fmt.Errorf("decode synthesis request: %w", err)
	}
	var envelope struct {
		OutputPath string `json:"output_path"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return synthesizeRequest{}, fmt.Errorf("decode synthesis request: %w", err)
	}
	request.OutputPath = envelope.OutputPath
	return request, nil
}

func synthesisUnits(synthesisPlan *plan.Plan) []map[string]any {
	if synthesisPlan == nil {
		return nil
	}
	units := make([]map[string]any, 0, len(synthesisPlan.Units))
	for index, unit := range synthesisPlan.Units {
		renderStart := unit.NoteStartMS + unit.ClosureMS - math.Max(0, unit.EffectivePreutteranceMS) + synthesisPlan.LeadingMarginMS
		units = append(units, map[string]any{
			"unit_index":                index,
			"position":                  unit.Position,
			"role":                      unit.Role,
			"mora":                      unit.Mora,
			"alias":                     unit.Alias,
			"source":                    unit.Source,
			"source_name":               filepath.Base(unit.Source),
			"silent":                    unit.Silent,
			"note_start_ms":             unit.NoteStartMS,
			"render_start_ms":           renderStart,
			"duration_ms":               unit.DurationMS,
			"offset_ms":                 unit.OffsetMS,
			"consonant_ms":              unit.ConsonantMS,
			"cutoff_ms":                 unit.CutoffMS,
			"preutterance_ms":           unit.PreutteranceMS,
			"overlap_ms":                unit.OverlapMS,
			"effective_preutterance_ms": unit.EffectivePreutteranceMS,
			"effective_consonant_ms":    unit.EffectiveConsonantMS,
			"effective_overlap_ms":      unit.EffectiveOverlapMS,
			"pitch_factor":              unit.PitchFactor,
			"energy_factor":             unit.EnergyFactor,
			"resampler_volume":          unit.ResamplerVolume,
			"resampler_volume_override": unit.ResamplerVolumeOverride,
			"pan":                       unit.Pan,
			"flags":                     unit.Flags,
			"effective_flags":           unit.EffectiveFlags,
		})
	}
	return units
}

func pcmPeaks(data []int16, channels int, maximumPoints int) (mins, maxs []float64) {
	if channels <= 0 || len(data) == 0 {
		return nil, nil
	}
	frames := len(data) / channels
	if frames <= 0 {
		return nil, nil
	}
	points := frames
	if maximumPoints > 0 && points > maximumPoints {
		points = maximumPoints
	}
	mins = make([]float64, points)
	maxs = make([]float64, points)
	for point := 0; point < points; point++ {
		start := point * frames / points
		end := (point + 1) * frames / points
		if end <= start {
			end = start + 1
		}
		minimum, maximum := 1.0, -1.0
		for frame := start; frame < end && frame < frames; frame++ {
			for channel := 0; channel < channels; channel++ {
				sample := float64(data[frame*channels+channel]) / 32768.0
				if sample < minimum {
					minimum = sample
				}
				if sample > maximum {
					maximum = sample
				}
			}
		}
		mins[point] = minimum
		maxs[point] = maximum
	}
	return mins, maxs
}

// beginSynthesis は中止できる context を返す。返した関数は合成の終わりに呼ぶ。
func (e *Engine) beginSynthesis() (context.Context, func()) {
	ctx, cancel := context.WithCancel(e.ctx)
	e.synthesisMu.Lock()
	e.synthesisSeq++
	id := e.synthesisSeq
	if e.synthesisCancels == nil {
		e.synthesisCancels = make(map[uint64]context.CancelFunc)
	}
	e.synthesisCancels[id] = cancel
	e.synthesisMu.Unlock()
	return ctx, func() {
		cancel()
		e.synthesisMu.Lock()
		delete(e.synthesisCancels, id)
		e.synthesisMu.Unlock()
	}
}

// cancelSynthesis は実行中の synthesize をすべて止める。合成は工程の区切りで context を見て中断する。
func (e *Engine) cancelSynthesis() {
	e.synthesisMu.Lock()
	defer e.synthesisMu.Unlock()
	for _, cancel := range e.synthesisCancels {
		cancel()
	}
}

func (e *Engine) synthesize(data []byte) (any, error) {
	request, err := decodeSynthesizeRequest(data)
	if err != nil {
		return nil, err
	}
	if request.Text == "" && request.ReadingOrKana() == "" {
		return nil, fmt.Errorf("text or reading is required")
	}
	if request.OutputPath == "" {
		return nil, fmt.Errorf("output_path is required")
	}
	ctx, end := e.beginSynthesis()
	defer end()
	result, err := e.synth.SynthesizeContext(ctx, request.InternalRequest())
	if err != nil {
		return nil, err
	}
	outputPath, err := filepath.Abs(request.OutputPath)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(outputPath), 0755); err != nil {
		return nil, err
	}
	if err := synth.WriteFiles(outputPath, result, synth.ExportOptions{}); err != nil {
		return nil, err
	}
	renderedPlan := result.RenderedPlan()
	leadingMarginMS := 0.0
	if renderedPlan != nil {
		leadingMarginMS = renderedPlan.LeadingMarginMS
	}
	waveformMin, waveformMax := pcmPeaks(result.Audio.Data, result.Audio.Channels, 2400)
	var pitchBase any
	if result.RenderReport != nil && result.RenderReport.PitchBase != nil {
		pitchBase = result.RenderReport.PitchBase
	}
	return map[string]any{
		"output_path":           outputPath,
		"reading":               result.Plan.Reading,
		"duration_ms":           result.DurationMS,
		"leading_margin_ms":     leadingMarginMS,
		"lab":                   result.Lab,
		"unit_count":            len(result.Plan.Units),
		"mora_durations_ms":     result.MoraDurationsMS,
		"mora_positions_ms":     result.MoraPositionsMS,
		"pitch_points":          result.PitchPoints,
		"pitch_base":            pitchBase,
		"units":                 synthesisUnits(renderedPlan),
		"waveform_min":          waveformMin,
		"waveform_max":          waveformMax,
		"waveform_sample_rate":  result.Audio.SampleRate,
		"prosody_model_applied": e.synth.ModelAvailable(request.ModelID),
		"feature_device":        e.synth.FeatureDevice(),
		"method":                request.Method,
		"logs":                  result.Logs,
	}, nil
}
