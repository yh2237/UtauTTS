package synth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/yh2237/UtauIDX/encoder"
	"github.com/yh2237/UtauTTS/internal/lifecycle"
	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/plugin"
	"github.com/yh2237/UtauTTS/internal/prosody"
	"github.com/yh2237/UtauTTS/internal/refspeech"
	"github.com/yh2237/UtauTTS/internal/render"
	"github.com/yh2237/UtauTTS/internal/settings"
	"github.com/yh2237/UtauTTS/internal/tts"
	"github.com/yh2237/UtauTTS/internal/tts/reference"
	"github.com/yh2237/UtauTTS/internal/voicebank"
	"github.com/yh2237/UtauTTS/internal/worldrender"
)

var ErrUnavailable = errors.New("unavailable")

// 合成の方式。Request.Methodに入れる。
const (
	MethodWaveformSynthesis = tts.MethodWaveformSynthesis
	MethodReferenceMatching = tts.MethodReferenceMatching
)

// ReferenceReadとReferenceFeaturesは、Web版が外で計算した参照照合の推論結果。
type (
	ReferenceRead     = reference.ReferenceRead
	ReferenceFeatures = reference.ReferenceFeatures
)

// SourcePathsは、合成で読む原音のパスを返す。Web版が先に読み込むために使う。
func SourcePaths(resolved ResolvedRequest) ([]string, error) {
	return tts.SynthesisSourcePaths(resolved.Config)
}

const DefaultApplyPitch = true

// 設定の既定値は設定表（internal/settings）から引き、入口ごとの差を防ぐ。
var (
	DefaultMoraDurationMS          = settings.Number("mora_duration_ms")
	DefaultPauseDurationMS         = settings.Number("pause_duration_ms")
	DefaultIntonationStrength      = settings.Number("intonation_strength")
	DefaultContextDuration         = settings.Bool("context_duration")
	DefaultContextDurationStrength = settings.Number("context_duration_strength")
	DefaultBoundaryTone            = settings.Bool("boundary_tone")
	DefaultBoundaryToneStrength    = settings.Number("boundary_tone_strength")
	DefaultStretchAdapt            = settings.Bool("stretch_adapt")
	DefaultStretchAdaptStrength    = settings.Number("stretch_adapt_strength")
	DefaultPauseContext            = settings.Bool("pause_context")
	DefaultPauseContextStrength    = settings.Number("pause_context_strength")
	DefaultTimingWarp              = settings.Bool("timing_warp")
	DefaultMicroprosody            = settings.Bool("microprosody")
	DefaultPronunciationCorrection = settings.Bool("pronunciation_correction")
)

// WorldOptionsはCLIのフラグで指定するWORLDの切り替え。nilは設定の既定値を使う。
type WorldOptions struct {
	TimingWarp              *bool
	Microprosody            *bool
	PronunciationCorrection *bool
}

func (options WorldOptions) timingWarp() bool {
	if options.TimingWarp == nil {
		return DefaultTimingWarp
	}
	return *options.TimingWarp
}

func (options WorldOptions) microprosody() bool {
	if options.Microprosody == nil {
		return DefaultMicroprosody
	}
	return *options.Microprosody
}

func (options WorldOptions) pronunciationCorrection() bool {
	if options.PronunciationCorrection == nil {
		return DefaultPronunciationCorrection
	}
	return *options.PronunciationCorrection
}

const DefaultReleaseMS = render.DefaultReleaseMS

// DefaultRequestは全入口が共通で使う既定のリクエスト。renderer settingsの既定値と同期させる。
func DefaultRequest() Request {
	return Request{
		MoraDurationMS:          DefaultMoraDurationMS,
		PauseDurationMS:         DefaultPauseDurationMS,
		IntonationStrength:      DefaultIntonationStrength,
		ContextDuration:         DefaultContextDuration,
		ContextDurationStrength: DefaultContextDurationStrength,
		BoundaryTone:            DefaultBoundaryTone,
		BoundaryToneStrength:    DefaultBoundaryToneStrength,
		StretchAdapt:            DefaultStretchAdapt,
		StretchAdaptStrength:    DefaultStretchAdaptStrength,
		PauseContext:            DefaultPauseContext,
		PauseContextStrength:    DefaultPauseContextStrength,
		ApplyPitch:              DefaultApplyPitch,
	}
}

type Request struct {
	PauseDurationSet bool   `json:"-"`
	Text             string `json:"text"`
	Reading          string `json:"reading"`
	Kana             string `json:"kana"`
	Language         string `json:"language"`
	Phonemizer       string `json:"phonemizer"`
	VoicebankID      string `json:"voicebank_id"`
	VoicebankPath    string `json:"-"`
	Tone             string `json:"tone"`
	Color            string `json:"color"`
	ModelID          string `json:"model_id"`
	ModelPath        string `json:"model_path"`
	Method           string `json:"method"`
	render.RenderSettings
	Classic     render.ClassicOptions `json:"-"`
	AliasPolicy voicebank.AliasPolicy `json:"alias_policy"`
	Dictionary  []DictionaryEntry     `json:"dictionary"`
	// 互換用の固定フィールド。同じIDがsettingsにあればそちらを優先する。
	MoraDurationMS        float64                  `json:"mora_duration_ms"`
	PauseDurationMS       float64                  `json:"pause_duration_ms"`
	LeadingPreutteranceMS float64                  `json:"leading_preutterance_ms"`
	MoraDurationsMS       []float64                `json:"mora_durations_ms"`
	PhoneWeights          [][]float64              `json:"phone_weights,omitempty"`
	ConsonantMS           []float64                `json:"consonant_ms,omitempty"`
	VowelMS               []float64                `json:"vowel_ms,omitempty"`
	UnitOverrides         []plan.UnitOverride      `json:"unit_overrides"`
	ReleaseMS             float64                  `json:"release_ms"`
	ReleaseSet            bool                     `json:"release_set"`
	ManualPitchPath       string                   `json:"-"`
	ManualPitch           *prosody.ManualPitchFile `json:"manual_pitch"`
	// PitchCurveはコーパス指定の固定ピッチ曲線。指定時は自動輪郭より優先される。
	PitchCurve              *render.PitchCurve     `json:"pitch_curve,omitempty"`
	ProsodyFeatures         []prosody.FeatureFrame `json:"-"`
	ProsodyPitchOnly        bool                   `json:"-"`
	PitchFactors            []float64              `json:"-"`
	IntonationStrength      float64                `json:"intonation_strength"`
	ContextDuration         bool                   `json:"context_duration"`
	ContextDurationStrength float64                `json:"context_duration_strength"`
	BoundaryTone            bool                   `json:"boundary_tone"`
	BoundaryToneStrength    float64                `json:"boundary_tone_strength"`
	StretchAdapt            bool                   `json:"stretch_adapt"`
	StretchAdaptStrength    float64                `json:"stretch_adapt_strength"`
	PauseContext            bool                   `json:"pause_context"`
	PauseContextStrength    float64                `json:"pause_context_strength"`
	ApplyPitch              bool                   `json:"apply_pitch"`
	CVVCTiming              string                 `json:"-"`
	CVVCTransitionGainSet   bool                   `json:"-"`
	CVVCTransitionGain      float64                `json:"-"`
	CVVCPreBoundaryFade     bool                   `json:"-"`
	World                   WorldOptions           `json:"-"`
	// Settingsは/api/settingsの設定をIDで指定する。使えない値は結果の診断で返す。
	Settings map[string]json.RawMessage `json:"settings,omitempty"`
}

func (request Request) Normalized() Request {
	if request.Reading == "" {
		request.Reading = request.Kana
	}
	request.Renderer = settings.NormalizeRenderer(request.Renderer)
	return request
}

// ResolvedRequestは合成へ渡す解決済み入力。CLIはUSTX出力にConfigを、GUI/HTTPは通常Synthesizeを使う。
type ResolvedRequest struct {
	Config tts.Config
	// Diagnosticsは使わなかった設定。合成結果の診断に加える。
	Diagnostics []render.RenderDiagnostic
}

type DictionaryEntry struct {
	Surface string `json:"surface"`
	Reading string `json:"reading"`
}

func DictionaryMap(entries []DictionaryEntry) map[string]string {
	result := make(map[string]string, len(entries))
	for _, entry := range entries {
		if entry.Surface == "" || entry.Reading == "" {
			continue
		}
		result[entry.Surface] = entry.Reading
	}
	return result
}

// VoicebankResolverは音源IDをルートパスへ解決する。空なら既定音源を選ぶ。
type VoicebankResolver interface {
	Resolve(id string) (path string, ok bool)
}

type Service struct {
	catalog             *plugin.Catalog
	openJTalkPath       string
	openJTalkDictionary string
	worldEnginePath     string
	renderers           *render.Registry
	voicebanks          VoicebankResolver
	scope               *lifecycle.Scope
}

type RendererInfo = render.RendererInfo

type RendererCatalog struct {
	Renderers    []string       `json:"renderers"`
	RendererInfo []RendererInfo `json:"renderer_info,omitempty"`
	Resamplers   []render.Tool  `json:"resamplers"`
	Wavtools     []render.Tool  `json:"wavtools"`
}

// RefreshToolsはresamplers/・wavtools/を次に使うときに探し直させる。
func (s *Service) RefreshTools() {
	s.renderers.RefreshTools()
}

func (s *Service) Renderers() RendererCatalog {
	infos := s.renderers.Infos()
	ids := make([]string, 0, len(infos))
	for _, info := range infos {
		ids = append(ids, info.ID)
	}
	tools := s.renderers.Tools()
	return RendererCatalog{
		Renderers:    ids,
		RendererInfo: infos,
		Resamplers:   tools.Resamplers,
		Wavtools:     tools.Wavtools,
	}
}

func (s *Service) ParseFlags(raw string, settings render.RenderSettings) (render.FlagSet, error) {
	return render.ParseFlags(raw, settings, s.renderers)
}

func NewService(catalog *plugin.Catalog, openJTalkPath, openJTalkDictionary string, voicebanks VoicebankResolver) *Service {
	return &Service{
		catalog:       catalog,
		openJTalkPath: openJTalkPath, openJTalkDictionary: openJTalkDictionary,
		renderers:  render.DefaultRegistry(),
		voicebanks: voicebanks,
	}
}

func (s *Service) SynthesizeContext(ctx context.Context, request Request) (*Result, error) {
	ctx, release, err := s.begin(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	resolved, err := s.ResolveSynthesis(request)
	if err != nil {
		return nil, err
	}
	resolved.Config.Context = s.bind(ctx)
	return SynthesizeResolved(resolved)
}

func (s *Service) ResolveSynthesis(request Request) (ResolvedRequest, error) {
	cfg, diagnostics, err := s.config(request, true)
	if err != nil {
		return ResolvedRequest{}, err
	}
	cfg.Context = s.bind(nil)
	return ResolvedRequest{Config: cfg, Diagnostics: diagnostics}, nil
}

func SynthesizeResolved(resolved ResolvedRequest) (*Result, error) {
	result, err := SynthesizeConfig(resolved.Config)
	if err != nil {
		return nil, err
	}
	result.SettingDiagnostics = resolved.Diagnostics
	return result, nil
}

func SynthesizeConfig(cfg tts.Config) (*Result, error) {
	var logs []string
	if cfg.Logf != nil {
		// 呼出し側が受け取りたい場合はそちらへも流す。
		forward := cfg.Logf
		cfg.Logf = func(line string) {
			logs = append(logs, line)
			forward(line)
		}
	} else {
		cfg.Logf = func(line string) { logs = append(logs, line) }
	}
	if scope := lifecycle.FromContext(cfg.Context); scope != nil {
		ctx, release, err := scope.Begin(cfg.Context)
		if err != nil {
			return nil, err
		}
		defer release()
		cfg.Context = ctx
	}
	result, err := tts.Synthesize(cfg)
	if err != nil {
		return nil, err
	}
	output, err := NewResult(result, cfg.Method)
	if err != nil {
		return nil, err
	}
	output.Logs = logs
	return output, nil
}

// 音声・音源を読み込まずに予測する。
func (s *Service) PredictProsodyContext(ctx context.Context, request Request) (*tts.ProsodyPreview, error) {
	ctx, release, err := s.begin(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	cfg, _, err := s.config(request, false)
	if err != nil {
		return nil, err
	}
	cfg.Context = ctx
	return tts.PredictProsody(cfg)
}

func (s *Service) AnalyzeContext(ctx context.Context, request Request) (*tts.ProsodyPreview, error) {
	ctx, release, err := s.begin(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	request = request.Normalized()
	if strings.TrimSpace(request.Language) == "" {
		return nil, fmt.Errorf("language is required: ja, en, zh, es, or pt")
	}
	dictionary := DictionaryMap(request.Dictionary)
	voicebankPath, err := s.resolveVoicebankPath(request, false)
	if err != nil {
		return nil, err
	}
	if linguistics.NormalizeLanguage(request.Language) == linguistics.LanguageEnglish && voicebankPath != "" {
		arpasing, _, err := voicebank.LoadARPAsingDictionary(voicebankPath)
		if err != nil {
			return nil, err
		}
		for surface, reading := range arpasing {
			if dictionary[surface] == "" {
				dictionary[surface] = reading
			}
		}
	}
	return tts.Analyze(tts.Config{
		Context: ctx, Text: request.Text, Reading: request.Reading,
		Language: request.Language, Phonemizer: request.Phonemizer,
		VoicebankPath: voicebankPath,
		Dictionary:    dictionary, OpenJTalkPath: s.openJTalkPath,
		OpenJTalkDictionaryPath: s.openJTalkDictionary,
	})
}

func (s *Service) resolveVoicebankPath(request Request, required bool) (string, error) {
	path := request.VoicebankPath
	if path == "" && s.voicebanks != nil && (required || request.VoicebankID != "") {
		if resolved, ok := s.voicebanks.Resolve(request.VoicebankID); ok {
			path = resolved
		}
	}
	if required && path == "" {
		if s.voicebanks == nil {
			return "", fmt.Errorf("%w: voicebank resolver is not configured", ErrUnavailable)
		}
		return "", fmt.Errorf("%w: voicebank not found", ErrUnavailable)
	}
	return path, nil
}

func (s *Service) bind(ctx context.Context) context.Context {
	if s.scope != nil {
		return s.scope.Bind(ctx)
	}
	return ctx
}

func (s *Service) begin(ctx context.Context) (context.Context, func(), error) {
	if s.scope != nil {
		return s.scope.Begin(ctx)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return ctx, func() {}, ctx.Err()
}

func (s *Service) config(request Request, requireVoicebank bool) (tts.Config, []render.RenderDiagnostic, error) {
	request = request.Normalized()
	if request.Method == "" {
		request.Method = tts.MethodWaveformSynthesis
	}
	if err := tts.ValidateMethod(request.Method); err != nil {
		return tts.Config{}, nil, err
	}
	if strings.TrimSpace(request.Language) == "" {
		return tts.Config{}, nil, fmt.Errorf("language is required: ja, en, zh, es, or pt")
	}
	if requireVoicebank && request.VoicebankID == "" && request.VoicebankPath == "" {
		return tts.Config{}, nil, fmt.Errorf("voicebank_id is required")
	}
	language := linguistics.NormalizeLanguage(request.Language)
	if request.ModelID != "" && request.ModelID != "none" && s.catalog != nil {
		if model, found := s.catalog.Model(request.ModelID); found {
			if err := validateModelLanguage(model.ID, model.Language, language); err != nil {
				return tts.Config{}, nil, err
			}
		}
	}
	modelPath := strings.TrimSpace(request.ModelPath)
	if modelPath == "" && request.ModelID == "" {
		modelPath = s.catalog.DefaultTensorPath("prosody", language)
	}
	if modelPath == "" {
		var err error
		modelPath, err = s.ResolveModel(request.ModelID)
		if err != nil {
			return tts.Config{}, nil, err
		}
	}
	if modelPath != "" && s.catalog != nil {
		if model, found := s.catalog.Model(modelPath); found {
			if err := validateModelLanguage(model.ID, model.Language, language); err != nil {
				return tts.Config{}, nil, err
			}
		}
	}
	reading := request.Reading
	cfg := tts.Config{
		PauseDurationSet:        request.PauseDurationSet,
		Method:                  request.Method,
		Text:                    request.Text,
		Reading:                 reading,
		Language:                request.Language,
		Phonemizer:              request.Phonemizer,
		Dictionary:              DictionaryMap(request.Dictionary),
		Tone:                    request.Tone,
		Color:                   request.Color,
		AliasPolicy:             request.AliasPolicy,
		RenderSettings:          request.RenderSettings,
		Renderers:               s.renderers,
		Classic:                 request.Classic,
		MoraDurationsMS:         request.MoraDurationsMS,
		PhoneWeights:            request.PhoneWeights,
		ConsonantMS:             request.ConsonantMS,
		VowelMS:                 request.VowelMS,
		UnitOverrides:           append([]plan.UnitOverride(nil), request.UnitOverrides...),
		ReleaseMS:               request.ReleaseMS,
		ReleaseSet:              request.ReleaseSet,
		ProsodyModelPath:        modelPath,
		AcousticModelPath:       s.catalog.DefaultTensorPath("acoustic", language),
		TimingModelPath:         s.catalog.DefaultTensorPath("timing", language),
		NoDefaultPitch:          strings.TrimSpace(request.ModelID) == "none",
		ManualPitchPath:         request.ManualPitchPath,
		ManualPitch:             request.ManualPitch,
		PitchCurve:              request.PitchCurve,
		ProsodyFeatures:         append([]prosody.FeatureFrame(nil), request.ProsodyFeatures...),
		ProsodyPitchOnly:        request.ProsodyPitchOnly,
		PitchFactors:            append([]float64(nil), request.PitchFactors...),
		ApplyPitch:              request.ApplyPitch,
		OpenJTalkPath:           s.openJTalkPath,
		OpenJTalkDictionaryPath: s.openJTalkDictionary,
		CVVCTiming:              request.CVVCTiming,
		CVVCTransitionGainSet:   request.CVVCTransitionGainSet,
		CVVCTransitionGain:      request.CVVCTransitionGain,
		CVVCPreBoundaryFade:     request.CVVCPreBoundaryFade,
	}
	cfg.Renderer = settings.NormalizeRenderer(cfg.Renderer)
	diagnostics := resolveSettings(request, &cfg)
	cfg.Renderer = settings.NormalizeRenderer(cfg.Renderer)
	cfg, err := tts.ResolveConfig(cfg)
	if err != nil {
		return tts.Config{}, nil, err
	}
	if err := plan.ValidateUnitOverrides(cfg.UnitOverrides); err != nil {
		return tts.Config{}, nil, err
	}
	voicebankPath, err := s.resolveVoicebankPath(request, requireVoicebank)
	if err != nil {
		return tts.Config{}, nil, err
	}
	cfg.VoicebankPath = voicebankPath
	cfg.ReferenceDir = s.referenceDir()
	if s.worldEnginePath != "" {
		cfg.WorldEnginePath = s.worldEnginePath
	} else {
		cfg.WorldEnginePath, _ = worldrender.ResolveEnginePath()
	}
	return cfg, diagnostics, nil
}

func (s *Service) ReferenceIndexProgress() refspeech.Progress {
	return reference.ReferenceIndexProgress()
}

func (s *Service) ReferenceIndexes() ([]refspeech.IndexInfo, error) {
	return reference.ReferenceIndexes()
}

func (s *Service) DeleteReferenceIndex(name string) (bool, error) {
	return reference.DeleteReferenceIndex(name)
}

func (s *Service) CancelReferenceIndex(jobID string) bool {
	return reference.CancelReferenceIndex(jobID)
}

func (s *Service) BuildReferenceIndex(request Request) (bool, error) {
	if strings.TrimSpace(request.Language) == "" {
		request.Language = linguistics.LanguageJapanese
	}
	if request.Method == "" {
		request.Method = tts.MethodReferenceMatching
	}
	cfg, _, err := s.config(request, true)
	if err != nil {
		return false, err
	}
	bank, err := voicebank.Load(cfg.VoicebankPath)
	if err != nil {
		return false, err
	}
	return reference.PrepareReferenceIndexStatus(cfg.ReferenceDir, bank, cfg.Tone, cfg.Color, cfg.WorldEnginePath)
}

func (s *Service) FeatureDevice() string {
	return encoder.LastDevice()
}

func (s *Service) ProvideReferenceInference(reads []reference.ReferenceRead, features []reference.ReferenceFeatures, prefetched []string) error {
	return reference.ProvideReferenceInference(s.referenceDir(), reads, features, prefetched)
}

func Languages() []tts.Language { return tts.Languages() }

func (s *Service) ReferenceProviders() []reference.ReferenceProviderInfo {
	return reference.ReferenceProviders(s.referenceDir())
}

// referenceDirは、抑揚モデルのあるフォルダのうち、参照照合のモデルを置いたフォルダを返す。
func (s *Service) referenceDir() string {
	if s.catalog == nil {
		return ""
	}
	for _, model := range s.catalog.Models {
		if model.Path == "" {
			continue
		}
		dir := filepath.Join(filepath.Dir(model.Path), reference.ReferenceDir)
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir
		}
	}
	return ""
}

// retiredModelIDsは同梱から外した抑揚モデルと、その代わりに使うモデル。
var retiredModelIDs = map[string]string{
	"frame-intonation-tcn-v9.1-t": "frame-intonation-tcn-v12",
	"frame-intonation-tcn-v10":    "frame-intonation-tcn-v12",
	"frame-intonation-tcn-v11":    "frame-intonation-tcn-v12",
}

func validateModelLanguage(id, modelLanguage, requestedLanguage string) error {
	modelLanguage = strings.TrimSpace(modelLanguage)
	if modelLanguage == "" {
		modelLanguage = linguistics.LanguageJapanese
	}
	if linguistics.NormalizeLanguage(modelLanguage) == requestedLanguage {
		return nil
	}
	return fmt.Errorf("%w: prosody model %q is for language %q, not %q", ErrUnavailable, id, modelLanguage, requestedLanguage)
}

func (s *Service) ResolveModel(id string) (string, error) {
	if id == "" || id == "none" {
		return "", nil
	}
	if s.catalog == nil {
		return "", fmt.Errorf("%w: model catalog is not initialized", ErrUnavailable)
	}
	model, found := s.catalog.Model(id)
	if !found {
		if replacement, retired := retiredModelIDs[id]; retired {
			return "", fmt.Errorf("%w: prosody model %q was retired; use %q", ErrUnavailable, id, replacement)
		}
		return "", fmt.Errorf("%w: prosody model %q not found", ErrUnavailable, id)
	}
	return model.Path, nil
}

func (s *Service) ModelAvailable(id string) bool {
	if id == "" || id == "none" || s.catalog == nil {
		return false
	}
	_, found := s.catalog.Model(id)
	return found
}

// RetiredModelIDsは、保存済みのプロジェクトを読み直す側へ読み替えの表を渡す。
// 読み替えるのはプロジェクトを持つGUIの役目なので、ここでは知らせるだけにする。
func RetiredModelIDs() map[string]string {
	result := make(map[string]string, len(retiredModelIDs))
	for id, replacement := range retiredModelIDs {
		result[id] = replacement
	}
	return result
}
