package tts

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/yh2237/UtauTTS/internal/acousticmodel"
	"github.com/yh2237/UtauTTS/internal/appinfo"
	"github.com/yh2237/UtauTTS/internal/atomicfile"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/render"
	"github.com/yh2237/UtauTTS/internal/spectralenvelope"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

const voiceAdaptationRevision = 5

type voiceAdaptationKey struct {
	model, phonemizer string
	bank              *voicebank.Bank
	affix             voicebank.Affix
	aliasPolicy       voicebank.AliasPolicy
}

type voiceAdaptation struct {
	turn  chan struct{}
	done  bool
	value *acousticmodel.Adaptation
	err   error
}

func PrepareVoice(cfg Config) error {
	cfg, err := ResolveConfig(cfg)
	if err != nil {
		return err
	}
	if _, err := ensureVoicebank(&cfg); err != nil {
		return fmt.Errorf("%w: load voicebank: %w", ErrUnavailable, err)
	}
	language, phonemizer, err := resolveLanguagePhonemizer(cfg)
	if err != nil {
		return err
	}
	cfg.Phonemizer, cfg.requestedAliasPolicy = phonemizer, requestedAliasPolicy(cfg)
	_, err = envelopeTarget(cfg, languageProfileFor(language))
	return err
}

func resolveVoiceAdaptation(cfg Config, model *acousticmodel.Model, texts []string) (*acousticmodel.Adaptation, error) {
	ctx := cfg.Context
	if ctx == nil {
		ctx = context.Background()
	}
	cache, err := cacheFor(ctx)
	if err != nil {
		return nil, err
	}
	affix, _, _ := cfg.Voicebank.AffixForToneAndColor(cfg.Tone, cfg.Color)
	key := voiceAdaptationKey{model: model.ID, phonemizer: cfg.Phonemizer, bank: cfg.Voicebank, affix: affix, aliasPolicy: cfg.requestedAliasPolicy}
	entry := cache.voiceAdaptation(key)
	select {
	case entry.turn <- struct{}{}:
		defer func() { <-entry.turn }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if entry.done {
		return entry.value, entry.err
	}
	file := newVoiceAdaptationFile(key)
	value := file.load()
	if value == nil {
		started := time.Now()
		value, err = measureVoiceAdaptation(cfg, model, texts)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err == nil {
			file.save(value)
			if cfg.Logf != nil {
				cfg.Logf(fmt.Sprintf("発音の補正: 音源の声に合わせました（%.1f 秒）", time.Since(started).Seconds()))
			}
		}
	}
	entry.value, entry.err, entry.done = value, err, true
	return value, err
}

func measureVoiceAdaptation(cfg Config, model *acousticmodel.Model, texts []string) (*acousticmodel.Adaptation, error) {
	var tracks []spectralenvelope.Track
	var failure error
	for batch := range slices.Chunk(texts, 4) {
		measured, err := measureVoice(cfg, batch)
		render.ClearWAVCache()
		if canceled := synthesisContextError(cfg.Context); canceled != nil {
			return nil, canceled
		}
		tracks = append(tracks, measured...)
		if err != nil {
			failure = err
		}
	}
	if len(tracks) == 0 {
		return nil, failure
	}
	return model.Adapt(tracks)
}

func measureVoice(cfg Config, texts []string) ([]spectralenvelope.Track, error) {
	var plans []*plan.Plan
	var failure error
	for _, text := range texts {
		planned, err := planVoice(cfg, text)
		if err != nil {
			failure = err
			continue
		}
		plans = append(plans, planned)
	}
	if len(plans) == 0 {
		return nil, failure
	}
	return render.MeasureEnvelopes(plans, render.Config{
		RenderSettings: render.RenderSettings{Renderer: render.RendererWorld}, Renderers: cfg.Renderers, Context: cfg.Context, WorldEnginePath: cfg.WorldEnginePath,
	})
}

func planVoice(cfg Config, text string) (*plan.Plan, error) {
	cfg, utterance, err := prepareSynthesis(Config{
		Context: cfg.Context, Voicebank: cfg.Voicebank, VoicebankPath: cfg.VoicebankPath, WorldEnginePath: cfg.WorldEnginePath, Renderers: cfg.Renderers,
		Text: text, Language: cfg.Language, Phonemizer: cfg.Phonemizer, Tone: cfg.Tone, Color: cfg.Color, AliasPolicy: cfg.requestedAliasPolicy,
		RenderSettings: render.RenderSettings{Renderer: render.RendererWorld},
	})
	if err != nil {
		return nil, err
	}
	planned, err := planWaveform(cfg, utterance)
	if err != nil {
		return nil, err
	}
	return planned.plan, nil
}

type voiceAdaptationFile struct {
	path   string
	source string
}

type voiceAdaptationRecord struct {
	Source     string                    `json:"source"`
	Adaptation *acousticmodel.Adaptation `json:"adaptation"`
}

func newVoiceAdaptationFile(key voiceAdaptationKey) voiceAdaptationFile {
	base, err := os.UserCacheDir()
	if err != nil {
		return voiceAdaptationFile{}
	}
	name := sha256.Sum256(fmt.Appendf(nil, "%s\x00%s\x00%s\x00%s\x00%s\x00%s", key.model, key.phonemizer, key.bank.Root, key.affix.Prefix, key.affix.Suffix, key.aliasPolicy))
	return voiceAdaptationFile{
		path:   filepath.Join(base, "UtauTTS", "voice-adaptation", fmt.Sprintf("%x.json", name[:16])),
		source: voicebankFingerprint(key.bank),
	}
}

func (file voiceAdaptationFile) load() *acousticmodel.Adaptation {
	data, err := os.ReadFile(file.path)
	var record voiceAdaptationRecord
	if err != nil || json.Unmarshal(data, &record) != nil || record.Source != file.source {
		return nil
	}
	return record.Adaptation
}

func (file voiceAdaptationFile) save(value *acousticmodel.Adaptation) {
	data, err := json.Marshal(voiceAdaptationRecord{Source: file.source, Adaptation: value})
	if file.path == "" || err != nil || os.MkdirAll(filepath.Dir(file.path), 0o755) != nil {
		return
	}
	_ = atomicfile.WriteFile(file.path, data)
}

func voicebankFingerprint(bank *voicebank.Bank) string {
	var data bytes.Buffer
	fmt.Fprintln(&data, appinfo.Version(), voiceAdaptationRevision)
	files := make(map[string]bool)
	for _, alias := range slices.Sorted(maps.Keys(bank.Entries)) {
		for _, entry := range bank.Entries[alias] {
			fmt.Fprintf(&data, "%q %+v\n", alias, entry)
			files[entry.Filename] = true
		}
	}
	for _, path := range slices.Sorted(maps.Keys(files)) {
		if info, err := os.Stat(path); err == nil {
			fmt.Fprintf(&data, "%q %d %d\n", path, info.Size(), info.ModTime().UnixNano())
		}
	}
	return fmt.Sprintf("%x", sha256.Sum256(data.Bytes()))
}
