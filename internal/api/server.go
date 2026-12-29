package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	utautts "github.com/yh2237/UtauTTS"
	"github.com/yh2237/UtauTTS/internal/appinfo"
	"github.com/yh2237/UtauTTS/internal/entryinput"
	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/render"
	"github.com/yh2237/UtauTTS/internal/settings"
	"github.com/yh2237/UtauTTS/internal/synth"
	"github.com/yh2237/UtauTTS/internal/voicebank"
	"github.com/yh2237/UtauTTS/internal/wavfile"
)

const (
	maxJSONRequestBytes    = 1 << 20
	maxTextRunes           = entryinput.MaxTextRunes
	maxBatchItems          = 16
	maxBatchWAVBytes       = 256 << 20
	maxManualPitchPoints   = 1000
	maxConcurrentSynthesis = 4
	maxConcurrentBatches   = 2
	defaultQueueTimeout    = 30 * time.Second
)

type Config struct {
	VoiceDir                           string
	OpenJTalkPath, OpenJTalkDictionary string
	ModelDirectories                   []string
	ToolDirectories                    []string
	// MaxConcurrentSynthesisは同時に実行する合成と読み解析の上限。0なら既定値。
	MaxConcurrentSynthesis int
	// MaxConcurrentBatchesは同時に実行する一括合成の上限。0なら既定値。
	MaxConcurrentBatches int
	// QueueTimeoutは実行枠が空くのを待つ上限。0なら既定値、負なら要求の切断まで待つ。
	QueueTimeout time.Duration
}

type Voicebank struct {
	ID              string                      `json:"id"`
	Name            string                      `json:"name"`
	Path            string                      `json:"path"`
	Kind            string                      `json:"kind,omitempty"`
	Types           []voicebank.SubbankOption   `json:"types,omitempty"`
	OtoFileCount    int                         `json:"oto_file_count"`
	PhonemeCount    int                         `json:"phoneme_count"`
	DiagnosticCount int                         `json:"diagnostic_count"`
	AliasCounts     map[voicebank.AliasKind]int `json:"alias_counts"`
	VCVContexts     map[string]int              `json:"vcv_contexts"`
	VCContexts      map[string]int              `json:"vc_contexts"`
	HasVC           bool                        `json:"has_vc"`
	HasInitialVCV   bool                        `json:"has_initial_vcv"`
	HasNContextVCV  bool                        `json:"has_n_context_vcv"`
}

type Server struct {
	mu               sync.RWMutex
	voicebanks       map[string]Voicebank
	synthesisSem     chan struct{}
	batchSem         chan struct{}
	synthesisWaiting atomic.Int64
	batchWaiting     atomic.Int64
	queueTimeout     time.Duration
	jobs             *jobStore
	closeMu          sync.Mutex
	closed           bool
	jobsWG           sync.WaitGroup
	jobCtx           context.Context
	jobCancel        context.CancelFunc
	voiceLibrary     *voicebank.Library
	runtime          *synth.Runtime
}

type apiVoicebankResolver struct {
	library *voicebank.Library
}

func (r apiVoicebankResolver) Resolve(id string) (string, bool) {
	summary, ok := r.library.Resolve(id)
	return summary.Path, ok
}

func New(config Config) (*Server, error) {
	voiceDir := voicebank.ResolveDirectory(config.VoiceDir)
	srv := &Server{
		voicebanks:   map[string]Voicebank{},
		synthesisSem: make(chan struct{}, concurrencyLimit(config.MaxConcurrentSynthesis, maxConcurrentSynthesis)),
		batchSem:     make(chan struct{}, concurrencyLimit(config.MaxConcurrentBatches, maxConcurrentBatches)),
		queueTimeout: config.QueueTimeout,
		jobs:         newJobStore(),
		voiceLibrary: voicebank.NewLibrary(voiceDir),
	}
	if srv.queueTimeout == 0 {
		srv.queueTimeout = defaultQueueTimeout
	}
	runtime, err := synth.NewRuntime(synth.RuntimeConfig{
		OpenJTalkPath: config.OpenJTalkPath, OpenJTalkDictionary: config.OpenJTalkDictionary,
		ModelDirectories: config.ModelDirectories,
		ToolDirectories:  config.ToolDirectories,
	}, apiVoicebankResolver{library: srv.voiceLibrary})
	if err != nil {
		return nil, err
	}
	srv.runtime = runtime
	if err := srv.loadVoiceDirectory(); err != nil {
		_ = runtime.Close()
		return nil, fmt.Errorf("load voicebanks from %s: %w", voiceDir, err)
	}
	if len(srv.voicebanks) == 0 {
		log.Printf("warning: no voicebanks found in %s", voiceDir)
	}
	srv.jobCtx, srv.jobCancel = context.WithCancel(context.Background())

	return srv, nil
}

func concurrencyLimit(configured, fallback int) int {
	if configured > 0 {
		return configured
	}
	return fallback
}

func (s *Server) Close() error {
	s.closeMu.Lock()
	if s.closed {
		s.closeMu.Unlock()
		return nil
	}
	s.closed = true
	s.closeMu.Unlock()
	if s.jobCancel != nil {
		s.jobCancel()
	}
	s.jobsWG.Wait()
	return s.runtime.Close()
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/openapi.yaml", s.handleOpenAPI)
	mux.HandleFunc("GET /api/voicebanks", s.handleListVoicebanks)
	mux.HandleFunc("POST /api/voicebanks/reload", s.handleReloadVoicebanks)
	mux.HandleFunc("POST /api/synthesize/audio", s.handleSynthesizeAudio)
	mux.HandleFunc("POST /api/synthesize/label", s.handleSynthesizeLabel)
	mux.HandleFunc("POST /api/synthesize/report", s.handleSynthesizeReport)
	mux.HandleFunc("POST /api/synthesize/batch", s.handleSynthesizeBatch)
	mux.HandleFunc("POST /api/synthesize/jobs", s.handleCreateSynthesisJob)
	mux.HandleFunc("GET /api/synthesize/jobs/{job_id}", s.handleSynthesisJob)
	mux.HandleFunc("GET /api/synthesize/jobs/{job_id}/audio", s.handleSynthesisJobAudio)
	mux.HandleFunc("GET /api/models", s.handleModels)
	mux.HandleFunc("GET /api/renderers", s.handleRenderers)
	mux.HandleFunc("GET /api/settings", s.handleSettings)
	mux.HandleFunc("POST /api/analyze", s.handleAnalyze)
	return localOnly(jsonRouterErrors(mux))
}

func (s *Server) loadVoiceDirectory() error {
	return s.runtime.Reload(s.reloadVoiceDirectory)
}

func (s *Server) reloadVoiceDirectory() error {
	if err := s.voiceLibrary.Reload(); err != nil {
		s.mu.Lock()
		s.voicebanks = map[string]Voicebank{}
		s.mu.Unlock()
		return err
	}
	items := s.voiceLibrary.List()
	inspected := make([]Voicebank, len(items))
	var wait sync.WaitGroup
	indexes := make(chan int)
	for range min(runtime.GOMAXPROCS(0), len(items)) {
		wait.Go(func() {
			for index := range indexes {
				id, summary := items[index].ID, items[index].Summary
				item, err := inspectVoicebank(summary.Path)
				if err != nil {
					log.Printf("voicebank metadata: %s: %v", summary.Path, err)
					item = Voicebank{Name: summary.Name, Path: summary.Path, Kind: summary.Kind}
				}
				item.ID = id
				inspected[index] = item
			}
		})
	}
	for index := range items {
		indexes <- index
	}
	close(indexes)
	wait.Wait()
	next := make(map[string]Voicebank, len(items))
	for _, item := range inspected {
		next[item.ID] = item
		log.Printf("voicebank: %s (%s)", item.Name, item.ID)
	}
	s.mu.Lock()
	s.voicebanks = next
	s.mu.Unlock()
	render.ClearWAVCache()
	return nil
}

func inspectVoicebank(path string) (Voicebank, error) {
	bank, err := voicebank.Load(path)
	if err != nil {
		return Voicebank{}, err
	}
	capabilities := bank.AliasCapabilities()
	return Voicebank{
		Name:            bank.Name,
		Path:            bank.Root,
		Kind:            "utau",
		Types:           bank.SubbankOptions(),
		OtoFileCount:    len(bank.OtoFiles),
		PhonemeCount:    bank.EntryCount(),
		DiagnosticCount: len(bank.Diagnostics),
		AliasCounts:     capabilities.Counts,
		VCVContexts:     capabilities.VCVContexts,
		VCContexts:      capabilities.VCContexts,
		HasVC:           capabilities.HasVC,
		HasInitialVCV:   capabilities.HasInitialVCV,
		HasNContextVCV:  capabilities.HasNContextVCV,
	}, nil
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok", "version": appinfo.Version(),
		"synthesis": s.concurrencyStatus(s.synthesisSem, &s.synthesisWaiting),
		"batch":     s.concurrencyStatus(s.batchSem, &s.batchWaiting),
	})
}

// concurrencyStatusは、実行枠の上限と使用中・待機中の件数を返す。
func (s *Server) concurrencyStatus(sem chan struct{}, waiting *atomic.Int64) map[string]int64 {
	return map[string]int64{"limit": int64(cap(sem)), "active": int64(len(sem)), "queued": waiting.Load()}
}

func (s *Server) handleModels(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"models": s.runtime.Catalog.Models})
}

func (s *Server) handleRenderers(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.runtime.Service.Renderers())
}

func (s *Server) handleSettings(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings.Visible(), "problems": s.runtime.Catalog.Problems})
}

func (s *Server) handleAnalyze(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Language   string                    `json:"language"`
		Text       string                    `json:"text"`
		Dictionary []utautts.DictionaryEntry `json:"dictionary"`
	}
	if err := decodeJSONBody(w, r, &request); err != nil {
		writeAPIError(w, jsonDecodeStatus(err), err)
		return
	}
	if request.Text == "" {
		writeAPIError(w, http.StatusBadRequest, invalidInput("text", "1-500 characters", "text is required"))
		return
	}
	if len([]rune(request.Text)) > maxTextRunes {
		writeAPIError(w, http.StatusRequestEntityTooLarge, invalidInput("text", fmt.Sprintf("at most %d characters", maxTextRunes), fmt.Sprintf("text is limited to %d characters", maxTextRunes)))
		return
	}
	if strings.TrimSpace(request.Language) == "" {
		writeAPIError(w, http.StatusBadRequest, invalidInput("language", linguistics.LanguageChoices(), "language is required"))
		return
	}
	release, status, err := s.acquire(r.Context(), s.synthesisSem, &s.synthesisWaiting)
	if err != nil {
		writeAPIError(w, status, err)
		return
	}
	defer release()
	preview, err := s.runtime.Service.AnalyzeContext(r.Context(), entryinput.Apply(utautts.Request{
		Text: request.Text, Language: request.Language, Dictionary: request.Dictionary,
	}, synth.DefaultRequest()))
	if err != nil {
		writeAPIError(w, contextErrorStatus(err, http.StatusUnprocessableEntity), err)
		return
	}
	items := make([]map[string]any, 0, len(preview.Morae))
	for index, mora := range preview.Morae {
		items = append(items, map[string]any{"position": index, "mora": mora.Text, "consonant": mora.Consonant, "vowel": mora.Vowel, "pause": mora.Pause})
	}
	writeJSON(w, http.StatusOK, map[string]any{"reading": preview.Reading, "morae": items})
}

func (s *Server) handleListVoicebanks(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"voicebanks": s.voicebankList()})
}

func (s *Server) voicebankList() []Voicebank {
	s.mu.RLock()
	list := make([]Voicebank, 0, len(s.voicebanks))
	for _, vb := range s.voicebanks {
		list = append(list, vb)
	}
	s.mu.RUnlock()
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	return list
}

func (s *Server) handleReloadVoicebanks(w http.ResponseWriter, _ *http.Request) {
	if err := s.loadVoiceDirectory(); err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"voicebanks": s.voicebankList()})
}

// synthesizeBodyは要求の本文を読んで合成する。失敗したら応答を書いてfalseを返す。
func (s *Server) synthesizeBody(w http.ResponseWriter, r *http.Request) (*synth.Result, bool) {
	var request SynthesisRequest
	if err := decodeJSONBody(w, r, &request); err != nil {
		writeAPIError(w, jsonDecodeStatus(err), err)
		return nil, false
	}
	result, status, err := s.synthesize(r.Context(), request)
	if err != nil {
		writeAPIError(w, status, err)
		return nil, false
	}
	return result, true
}

func writeSynthesisHeaders(w http.ResponseWriter, contentType string, report synth.Report) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-UtauTTS-Method", report.Method)
	w.Header().Set("X-UtauTTS-Reading", report.Reading)
	w.Header().Set("X-UtauTTS-Diagnostic-Count", strconv.Itoa(len(report.Diagnostics)))
	w.WriteHeader(http.StatusOK)
}

func (s *Server) handleSynthesizeAudio(w http.ResponseWriter, r *http.Request) {
	result, ok := s.synthesizeBody(w, r)
	if !ok {
		return
	}
	writeSynthesisHeaders(w, "audio/wav", result.Report())
	if _, err := w.Write(wavfile.Bytes(result.Audio)); err != nil {
		log.Printf("write synthesis response: %v", err)
	}
}

func (s *Server) handleSynthesizeLabel(w http.ResponseWriter, r *http.Request) {
	result, ok := s.synthesizeBody(w, r)
	if !ok {
		return
	}
	writeSynthesisHeaders(w, "text/plain; charset=utf-8", result.Report())
	if _, err := io.WriteString(w, result.Lab); err != nil {
		log.Printf("write label response: %v", err)
	}
}

func (s *Server) handleSynthesizeReport(w http.ResponseWriter, r *http.Request) {
	if result, ok := s.synthesizeBody(w, r); ok {
		writeJSON(w, http.StatusOK, result.Report())
	}
}

func (s *Server) synthesize(ctx context.Context, request SynthesisRequest) (*synth.Result, int, error) {
	if status, err := validateSynthesisRequest(request); err != nil {
		return nil, status, err
	}
	release, status, err := s.acquire(ctx, s.synthesisSem, &s.synthesisWaiting)
	if err != nil {
		return nil, status, err
	}
	defer release()
	return s.synthesizeAdmitted(ctx, request)
}

// synthesizeAdmittedは、入力の検証と実行枠の取得を済ませたあとの合成。
func (s *Server) synthesizeAdmitted(ctx context.Context, request SynthesisRequest) (*synth.Result, int, error) {
	result, err := s.runtime.Service.SynthesizeContext(ctx, request.InternalRequest())
	if err != nil {
		if errors.Is(err, synth.ErrUnavailable) {
			return nil, http.StatusBadRequest, err
		}
		return nil, contextErrorStatus(err, http.StatusUnprocessableEntity), err
	}
	if result == nil || result.Audio == nil || len(result.Audio.Data) == 0 {
		return nil, http.StatusUnprocessableEntity, errors.New("synthesis produced empty audio")
	}
	return result, http.StatusOK, nil
}

// validateSynthesisRequestは、合成の前に要求の形を確かめる。
// 必須項目の欠落と範囲外の値は400、上限超過は413で返す。
func validateSynthesisRequest(request SynthesisRequest) (int, error) {
	reading := request.ReadingOrKana()
	if reading == "" && request.Text == "" {
		return http.StatusBadRequest, invalidInput("text", "text, reading, or kana with 1-500 characters", "text or reading is required")
	}
	if len([]rune(request.Text)) > maxTextRunes || len([]rune(reading)) > maxTextRunes {
		return http.StatusRequestEntityTooLarge, invalidInput("text", fmt.Sprintf("at most %d characters", maxTextRunes), fmt.Sprintf("text and reading are limited to %d characters", maxTextRunes))
	}
	if err := synth.ValidateMethod(request.Method); err != nil {
		return http.StatusBadRequest, &inputError{field: "method", expected: fmt.Sprintf("%q", synth.MethodWaveformSynthesis), err: err}
	}
	if strings.TrimSpace(request.Language) == "" {
		return http.StatusBadRequest, invalidInput("language", linguistics.LanguageChoices(), "language is required")
	}
	if strings.TrimSpace(request.VoicebankID) == "" {
		return http.StatusBadRequest, invalidInput("voicebank_id", "a registered voicebank ID from GET /api/voicebanks", "voicebank_id is required")
	}
	const minMoraMS = float64(settings.MinMoraDurationMS)
	for _, duration := range []struct {
		field string
		value float64
		max   float64
	}{
		{"mora_duration_ms", request.MoraDurationMS, settings.MaxMoraDurationMS},
		{"pause_duration_ms", request.PauseDurationMS, settings.MaxPauseDurationMS},
		{"leading_preutterance_ms", request.LeadingPreutteranceMS, settings.MaxLeadingPreutteranceMS},
		{"release_ms", request.ReleaseMS, settings.MaxReleaseMS},
	} {
		tooSmall := duration.value < 0
		message := fmt.Sprintf("%s must be between 0 and %g", duration.field, duration.max)
		if duration.field == "mora_duration_ms" && duration.value > 0 && duration.value < minMoraMS {
			tooSmall = true
			message = fmt.Sprintf("%s must be 0 or between %g and %g", duration.field, minMoraMS, duration.max)
		}
		if tooSmall || duration.value > duration.max {
			return http.StatusBadRequest, invalidInput(duration.field, fmt.Sprintf("0..%g", duration.max), message)
		}
	}
	for _, strength := range []struct {
		field string
		value float64
	}{
		{"context_duration_strength", request.ContextDurationStrength},
		{"boundary_tone_strength", request.BoundaryToneStrength},
		{"stretch_adapt_strength", request.StretchAdaptStrength},
		{"pause_context_strength", request.PauseContextStrength},
	} {
		if strength.value < 0 || strength.value > settings.MaxCorrectionStrength {
			return http.StatusBadRequest, invalidInput(strength.field, fmt.Sprintf("0..%d", settings.MaxCorrectionStrength), fmt.Sprintf("%s must be between 0 and %d", strength.field, settings.MaxCorrectionStrength))
		}
	}
	if err := plan.ValidateUnitOverrides(request.UnitOverrides); err != nil {
		return http.StatusBadRequest, invalidInput("unit_overrides", "valid timing and level values", err.Error())
	}
	if len(request.MoraDurationsMS) > maxTextRunes {
		return http.StatusRequestEntityTooLarge, invalidInput("mora_durations_ms", fmt.Sprintf("at most %d values", maxTextRunes), "mora duration settings contain too many values")
	}
	for _, duration := range request.MoraDurationsMS {
		if duration < 0 || duration > settings.MaxPauseDurationMS {
			return http.StatusBadRequest, invalidInput("mora_durations_ms", fmt.Sprintf("each value 0..%d", settings.MaxPauseDurationMS), "mora duration settings are outside the supported range")
		}
	}
	if request.IntonationStrength < 0 || request.IntonationStrength > settings.MaxIntonationStrength {
		return http.StatusBadRequest, invalidInput("intonation_strength", fmt.Sprintf("0..%g", settings.MaxIntonationStrength), fmt.Sprintf("intonation_strength must be between 0 and %.0f", settings.MaxIntonationStrength))
	}
	if request.ManualPitch != nil && len(request.ManualPitch.Points) > maxManualPitchPoints {
		return http.StatusRequestEntityTooLarge, invalidInput("manual_pitch.points", fmt.Sprintf("at most %d points", maxManualPitchPoints), fmt.Sprintf("manual pitch supports at most %d points", maxManualPitchPoints))
	}
	return http.StatusOK, nil
}

// acquireは実行枠を取る。枠が空かないままQueueTimeoutを過ぎたら429を返す。
func (s *Server) acquire(ctx context.Context, sem chan struct{}, waiting *atomic.Int64) (func(), int, error) {
	waiting.Add(1)
	defer waiting.Add(-1)
	var expired <-chan time.Time
	if s.queueTimeout > 0 {
		timer := time.NewTimer(s.queueTimeout)
		defer timer.Stop()
		expired = timer.C
	}
	select {
	case sem <- struct{}{}:
		return func() { <-sem }, http.StatusOK, nil
	case <-ctx.Done():
		return nil, http.StatusRequestTimeout, ctx.Err()
	case <-expired:
		return nil, http.StatusTooManyRequests, errors.New("synthesis queue is full; retry later")
	}
}

func contextErrorStatus(err error, fallback int) int {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return http.StatusRequestTimeout
	}
	return fallback
}
