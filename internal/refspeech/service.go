package refspeech

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/yh2237/UtauIDX/encoder"
	"github.com/yh2237/UtauIDX/index"
	idxservice "github.com/yh2237/UtauIDX/service"
	"github.com/yh2237/UtauIDX/speechpool"
	"github.com/yh2237/UtauIDX/vocoder"
	"github.com/yh2237/UtauTTS/internal/worldrender"
)

type IndexState string

const (
	IndexMissing  IndexState = ""
	IndexBuilding IndexState = "building"
	IndexReady    IndexState = "ready"
	IndexFailed   IndexState = "failed"
)

type IndexStatus struct {
	State    IndexState `json:"state"`
	Progress float64    `json:"progress,omitempty"`
	Error    string     `json:"error,omitempty"`
}

type Service struct {
	models      Models
	cacheDir    string
	mu          sync.Mutex
	engineMu    sync.Mutex
	foreground  sync.RWMutex
	engine      *Engine
	idxServices map[string]*idxservice.Service
	worlds      map[string]*worldrender.World
	cleanupOnce sync.Once
	cleanupLog  string
}

var (
	sharedMu       sync.Mutex
	sharedServices = map[string]*Service{}
	stageMu        sync.Mutex
	currentStage   string
)

type Progress struct {
	Building bool             `json:"building"`
	Progress float64          `json:"progress"`
	Failed   []string         `json:"failed,omitempty"`
	Stage    string           `json:"stage,omitempty"`
	Device   string           `json:"device,omitempty"`
	Revision uint64           `json:"revision"`
	Jobs     []idxservice.Job `json:"jobs,omitempty"`
}

func CurrentProgress() Progress {
	stageMu.Lock()
	stage := currentStage
	stageMu.Unlock()
	result := Progress{Stage: stage, Device: encoder.LastDevice()}
	sharedMu.Lock()
	services := make([]*Service, 0, len(sharedServices))
	for _, service := range sharedServices {
		services = append(services, service)
	}
	sharedMu.Unlock()
	for _, service := range services {
		service.mu.Lock()
		indexes := make([]*idxservice.Service, 0, len(service.idxServices))
		for _, idxsvc := range service.idxServices {
			indexes = append(indexes, idxsvc)
		}
		service.mu.Unlock()
		for _, idxsvc := range indexes {
			manager := idxsvc.Jobs()
			result.Revision += manager.Revision()
			for _, job := range manager.Jobs() {
				result.Jobs = append(result.Jobs, job)
				switch job.State {
				case idxservice.StateQueued, idxservice.StateBuilding:
					result.Building = true
					result.Progress += job.Progress
				case idxservice.StateFailed:
					result.Failed = append(result.Failed, fmt.Sprintf("%s: %s", job.Voicebank, job.Error))
				}
			}
		}
	}
	if result.Building {
		var active int
		for _, job := range result.Jobs {
			if job.State == idxservice.StateQueued || job.State == idxservice.StateBuilding {
				active++
			}
		}
		result.Progress /= float64(active)
	}
	return result
}

func CancelIndexJob(jobID string) bool {
	sharedMu.Lock()
	services := make([]*Service, 0, len(sharedServices))
	for _, service := range sharedServices {
		services = append(services, service)
	}
	sharedMu.Unlock()
	var canceled bool
	for _, service := range services {
		service.mu.Lock()
		indexes := make([]*idxservice.Service, 0, len(service.idxServices))
		for _, idxsvc := range service.idxServices {
			indexes = append(indexes, idxsvc)
		}
		service.mu.Unlock()
		for _, idxsvc := range indexes {
			canceled = idxsvc.Jobs().Cancel(jobID) || canceled
		}
	}
	return canceled
}

func SetStage(stage string) {
	stageMu.Lock()
	currentStage = stage
	stageMu.Unlock()
}

func Shared(models Models, cacheDir string) *Service {
	key := strings.Join([]string{models.KokoroWeights, models.KokoroConfig, models.KokoroVoice,
		models.ZhWeights, models.ZhConfig, models.ZhVoice, sharedVoicesKey(models.SharedVoices),
		models.WavLM, models.Espeak, models.EspeakConfig, models.EspeakPreprocessor,
		models.Whisper, models.WhisperConfig, strings.Join(models.ExternalEncoders, ","), cacheDir}, "\x00")
	sharedMu.Lock()
	defer sharedMu.Unlock()
	if service, ok := sharedServices[key]; ok {
		return service
	}
	service := &Service{models: models, cacheDir: cacheDir, idxServices: map[string]*idxservice.Service{}, worlds: map[string]*worldrender.World{}}
	sharedServices[key] = service
	return service
}

func sharedVoicesKey(voices map[string]string) string {
	keys := make([]string, 0, len(voices))
	for key := range voices {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var builder strings.Builder
	for _, key := range keys {
		builder.WriteString(key)
		builder.WriteByte('=')
		builder.WriteString(voices[key])
		builder.WriteByte('\x00')
	}
	return builder.String()
}

func CloseAll() error {
	sharedMu.Lock()
	services := sharedServices
	sharedServices = map[string]*Service{}
	sharedMu.Unlock()

	var indexes []*idxservice.Service
	var worlds []*worldrender.World
	var engines []*Engine
	for _, service := range services {
		service.mu.Lock()
		for _, idxsvc := range service.idxServices {
			indexes = append(indexes, idxsvc)
		}
		for _, world := range service.worlds {
			worlds = append(worlds, world)
		}
		if service.engine != nil {
			engines = append(engines, service.engine)
			service.engine = nil
		}
		service.idxServices = nil
		service.worlds = nil
		service.mu.Unlock()
	}

	var err error
	for _, idxsvc := range indexes {
		err = errors.Join(err, idxsvc.Close())
		idxsvc.Jobs().Close()
	}
	for _, world := range worlds {
		err = errors.Join(err, world.Close())
	}
	for _, engine := range engines {
		err = errors.Join(err, engine.Close())
	}
	return err
}

func (s *Service) CleanupCache() string {
	s.cleanupOnce.Do(func() {
		result, err := Cleanup(s.cacheDir)
		if err != nil {
			s.cleanupLog = fmt.Sprintf("索引のキャッシュを整理できませんでした: %v", err)
			return
		}
		s.cleanupLog = result.Summary()
	})
	return s.cleanupLog
}

func DefaultCacheDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "UtauTTS", "reference-index")
	migrateLegacyCacheDir(base, dir)
	return dir, nil
}

const legacyCacheName = "english-reference"

func migrateLegacyCacheDir(base, dir string) {
	if _, err := os.Stat(dir); err == nil {
		return
	}
	legacy := filepath.Join(base, "UtauTTS", legacyCacheName)
	if _, err := os.Stat(legacy); err != nil {
		return
	}
	_ = os.Rename(legacy, dir)
}

func (s *Service) openEngine() (*Engine, error) {
	s.engineMu.Lock()
	defer s.engineMu.Unlock()
	if s.engine == nil {
		engine, err := Open(s.models)
		if err != nil {
			return nil, err
		}
		s.engine = engine
	}
	return s.engine, nil
}

func (s *Service) indexService(worldEnginePath string) (*idxservice.Service, error) {
	if worldEnginePath == "" {
		return nil, errors.New("reference synthesis needs the UtauTTS WORLD engine")
	}
	engine, err := s.openEngine()
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if idxsvc := s.idxServices[worldEnginePath]; idxsvc != nil {
		return idxsvc, nil
	}
	world, err := worldrender.OpenWorld(worldEnginePath)
	if err != nil {
		return nil, err
	}
	rev := configuredReversedPool()
	idxsvc, err := idxservice.New(idxservice.Config{
		CacheDir: s.cacheDir, World: world, Renderer: &worldPhraseRenderer{worldPath: worldEnginePath},
		Encoders: engine.registry, PoolMode: configuredPoolMode(), ReversedPool: &rev,
	})
	if err != nil {
		_ = world.Close()
		return nil, err
	}
	if s.idxServices == nil {
		s.idxServices = make(map[string]*idxservice.Service)
	}
	if s.worlds == nil {
		s.worlds = make(map[string]*worldrender.World)
	}
	s.idxServices[worldEnginePath] = idxsvc
	s.worlds[worldEnginePath] = world
	return idxsvc, nil
}

func indexSpec(root, color string, entries []speechpool.Entry, tone []string) idxservice.IndexSpec {
	spec := idxservice.IndexSpec{BankRoot: root, Color: color, Entries: entries}
	if len(tone) > 0 {
		spec.Tone = tone[0]
	}
	return spec
}

func statusFromJob(job idxservice.Job) IndexStatus {
	state := IndexState(job.State)
	if job.State == idxservice.StateQueued {
		state = IndexBuilding
	}
	if job.State == idxservice.StateCanceled {
		state = IndexFailed
	}
	return IndexStatus{State: state, Progress: job.Progress, Error: job.Error}
}

func (s *Service) Prepare(root, color string, entries []speechpool.Entry, world string, tone ...string) {
	_ = s.PrepareStatus(root, color, entries, world, tone...)
}

func (s *Service) Index(ctx context.Context, root, color string, entries []speechpool.Entry, world string, tone ...string) (*index.Index, error) {
	return s.index(ctx, root, color, entries, world, nil, tone...)
}

func (s *Service) hasCachedIndex(spec idxservice.IndexSpec) bool {
	if s.cacheDir == "" {
		return false
	}
	infos, err := idxservice.ListIndexes(s.cacheDir)
	if err != nil {
		return false
	}
	root := filepath.Clean(spec.BankRoot)
	for _, info := range infos {
		if !info.Stale && info.Source == root && info.Color == spec.Color && info.Tone == spec.Tone {
			return true
		}
	}
	return false
}

func filesPrefetchKey(spec idxservice.IndexSpec) string {
	return fmt.Sprintf("%s|%s|%s|%d", filepath.Clean(spec.BankRoot), spec.Color, spec.Tone, len(spec.Entries))
}

func (s *Service) index(ctx context.Context, root, color string, entries []speechpool.Entry, world string, logf func(string), tone ...string) (*index.Index, error) {
	idxsvc, err := s.indexService(world)
	if err != nil {
		return nil, err
	}
	spec := indexSpec(root, color, entries, tone)
	if s.engine.external && !s.hasCachedIndex(spec) {
		if err := s.engine.filesJob(filesPrefetchKey(spec), entries); err != nil {
			return nil, err
		}
	}
	idx, err := idxsvc.EnsureIndex(ctx, spec, false, logf)
	if err == nil && s.engine.external && s.cacheDir != "" {
		_ = os.RemoveAll(filepath.Join(s.cacheDir, "parts"))
	}
	return idx, wrapNeedInference(err)
}

func (s *Service) Speak(ctx context.Context, id, root, color string, entries []speechpool.Entry, world string, pieces []Piece, options Options) (Speech, error) {
	reference, err := s.Read(id, pieces, options.Speed, options.Durations)
	if err != nil {
		return Speech{}, err
	}
	return s.SpeakReference(ctx, root, color, entries, world, reference, options)
}

func (s *Service) Read(id string, pieces []Piece, speed float32, durations []int) (Reference, error) {
	engine, err := s.openEngine()
	if err != nil {
		return Reference{}, err
	}
	s.foreground.RLock()
	defer s.foreground.RUnlock()
	return engine.Read(id, pieces, speed, durations)
}

func (s *Service) SpeakReference(ctx context.Context, root, color string, entries []speechpool.Entry, world string, reference Reference, options Options, tone ...string) (Speech, error) {
	idx, err := s.index(ctx, root, color, entries, world, options.Logf, tone...)
	if err != nil {
		return Speech{}, err
	}
	idxsvc, err := s.indexService(world)
	if err != nil {
		return Speech{}, err
	}
	rate := reference.SampleRate
	if rate <= 0 {
		rate = kokoroRate
	}
	audio := make([]float64, len(reference.Audio))
	for i, v := range reference.Audio {
		audio[i] = float64(v)
	}
	result, err := idxsvc.ConvertWithIndex(idx, idxservice.ConvertRequest{
		Audio: audio, SampleRate: rate, QueryKey: reference.Key,
		ReferenceF0: reference.F0, ReferenceF0FrameMS: kokoroF0FrameMS,
		CenterHz: options.CenterHz, PitchScale: options.PitchScale,
		PitchCents: options.PitchCents, PitchLeadingMS: reference.LeadingMS(),
		ReplacePitch: options.ReplacePitch, ContinuityBonus: options.ContinuityBonus,
		Warp: func(channels map[string][]float32, dims map[string]int, analysis *vocoder.ReferenceAnalysis) {
			warpQuery(options.Warp, reference.LeadingMS(), channels, dims, analysis)
		},
		Logf: options.Logf,
	})
	if err != nil {
		return Speech{}, wrapNeedInference(err)
	}
	return Speech{Audio: result.Audio, SampleRate: result.SampleRate, Timing: reference.Timing, F0: result.F0, AutomaticF0: result.AutomaticF0}, nil
}

func (s *Service) SpeakAudio(ctx context.Context, root, color string, entries []speechpool.Entry, world string, audio []float64, rate int, options AudioOptions, tone ...string) (Speech, error) {
	idx, err := s.index(ctx, root, color, entries, world, options.Logf, tone...)
	if err != nil {
		return Speech{}, err
	}
	idxsvc, err := s.indexService(world)
	if err != nil {
		return Speech{}, err
	}
	result, err := idxsvc.ConvertWithIndex(idx, idxservice.ConvertRequest{
		Audio: audio, SampleRate: rate, CenterHz: options.CenterHz, PitchScale: options.PitchScale,
		PitchSemitones: options.PitchSemitones, ContinuityBonus: options.ContinuityBonus, Logf: options.Logf,
	})
	if err != nil {
		return Speech{}, wrapNeedInference(err)
	}
	return Speech{Audio: result.Audio, SampleRate: result.SampleRate, F0: result.F0, AutomaticF0: result.AutomaticF0}, nil
}

func (s *Service) ReadProsody(id string, pieces []Piece, speed float32, durations []int) (Reference, error) {
	engine, err := s.openEngine()
	if err != nil {
		return Reference{}, err
	}
	s.foreground.RLock()
	defer s.foreground.RUnlock()
	return engine.ReadProsody(id, pieces, speed, durations)
}

func (s *Service) ProvideRead(key string, durations []int, f0, audio []float32) error {
	engine, err := s.openEngine()
	if err != nil {
		return err
	}
	return engine.ProvideRead(key, durations, f0, audio)
}

func (s *Service) ProvidePrefetched(key string) error {
	engine, err := s.openEngine()
	if err != nil {
		return err
	}
	engine.ProvidePrefetched(key)
	return nil
}

func (s *Service) ProvideFeatures(encoderID, key string, values []float32, frames, dims int) error {
	engine, err := s.openEngine()
	if err != nil {
		return err
	}
	return engine.ProvideFeatures(encoderID, key, values, frames, dims)
}
