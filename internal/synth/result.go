package synth

import (
	"fmt"

	"github.com/yh2237/UtauTTS/internal/label"
	"github.com/yh2237/UtauTTS/internal/render"
	"github.com/yh2237/UtauTTS/internal/sidecar"
	"github.com/yh2237/UtauTTS/internal/tts"
	"github.com/yh2237/UtauTTS/internal/wavfile"
)

type AnalysisMora struct {
	Position  int    `json:"position"`
	Mora      string `json:"mora"`
	Consonant string `json:"consonant"`
	Vowel     string `json:"vowel"`
	Pause     bool   `json:"pause"`
}

type Analysis struct {
	Reading string         `json:"reading"`
	Morae   []AnalysisMora `json:"morae"`
}

func AnalysisFromPreview(preview *tts.ProsodyPreview) Analysis {
	result := Analysis{Reading: preview.Reading, Morae: make([]AnalysisMora, len(preview.Morae))}
	for i, m := range preview.Morae {
		result.Morae[i] = AnalysisMora{Position: i, Mora: m.Text, Consonant: m.Consonant, Vowel: m.Vowel, Pause: m.Pause}
	}
	return result
}

type Result struct {
	*tts.Result
	DurationMS float64
	Lab        string
	Logs       []string
	// SettingDiagnosticsは使わなかった設定。
	SettingDiagnostics []render.RenderDiagnostic
}

func NewResult(result *tts.Result) (*Result, error) {
	if result == nil || result.Audio == nil {
		return nil, fmt.Errorf("synthesis result contains no audio")
	}
	durationMS := float64(len(result.Audio.Data)/max(1, result.Audio.Channels)) * 1000 / float64(result.Audio.SampleRate)
	lab, err := label.HTS(result.Voicebank, result.RenderedPlan(), result.MoraDurationsMS, durationMS)
	if err != nil {
		return nil, fmt.Errorf("build phoneme label: %w", err)
	}
	return &Result{Result: result, DurationMS: durationMS, Lab: lab}, nil
}

func (r *Result) Diagnostics() []render.RenderDiagnostic {
	return append(make([]render.RenderDiagnostic, 0), r.SettingDiagnostics...)
}

// ReportはPCMを含まないCLI・HTTP共通の結果情報。
type Report struct {
	Reading       string                    `json:"reading"`
	Method        string                    `json:"method"`
	DurationMS    float64                   `json:"duration_ms"`
	SampleRate    int                       `json:"sample_rate"`
	Channels      int                       `json:"channels"`
	UnitCount     int                       `json:"unit_count"`
	PhonemeLabels string                    `json:"phoneme_labels"`
	Diagnostics   []render.RenderDiagnostic `json:"diagnostics"`
	Logs          []string                  `json:"logs,omitempty"`
}

func (r *Result) Report() Report {
	return Report{
		Reading: r.Plan.Reading, Method: MethodWaveformSynthesis, DurationMS: r.DurationMS,
		SampleRate: r.Audio.SampleRate, Channels: r.Audio.Channels, UnitCount: len(r.Plan.Units),
		PhonemeLabels: r.Lab, Diagnostics: r.Diagnostics(), Logs: r.Logs,
	}
}

type ExportOptions struct {
	Text         string
	WriteText    bool
	WriteLab     bool
	TextEncoding string
}

func WriteFiles(wavPath string, result *Result, options ExportOptions) error {
	if result == nil || result.Audio == nil {
		return fmt.Errorf("synthesis result contains no audio")
	}
	if err := wavfile.Write(wavPath, result.Audio); err != nil {
		return err
	}
	return WriteSidecars(wavPath, options, result.Lab)
}

func WriteSidecars(wavPath string, options ExportOptions, lab string) error {
	return sidecar.Write(wavPath, sidecar.Options{
		WriteText: options.WriteText,
		WriteLab:  options.WriteLab,
		Encoding:  options.TextEncoding,
		Text:      options.Text,
		Lab:       lab,
	})
}
