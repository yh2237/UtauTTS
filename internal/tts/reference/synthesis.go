package reference

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"time"

	"github.com/yh2237/UtauIDX/speechpool"
	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/prosody"
	"github.com/yh2237/UtauTTS/internal/refspeech"
	"github.com/yh2237/UtauTTS/internal/render"
	"github.com/yh2237/UtauTTS/internal/settings"
	"github.com/yh2237/UtauTTS/internal/tts"
	"github.com/yh2237/UtauTTS/internal/voicebank"
	"github.com/yh2237/audiodsp/wav"
)

// ReferenceModelsは参照照合に使うモデルの場所を返す。
func ReferenceModels(dir string) refspeech.Models {
	shared := map[string]string{}
	have := referenceFiles(dir)
	for _, spec := range refspeech.Providers() {
		if spec.SharedVoice != "" && have(spec.SharedVoice) {
			shared[spec.ID] = filepath.Join(dir, spec.SharedVoice)
		}
	}
	models := refspeech.Models{
		SharedVoices:  shared,
		KokoroWeights: filepath.Join(dir, refspeech.KokoroWeightsFile),
		KokoroConfig:  filepath.Join(dir, "config.json"),
		KokoroVoice:   filepath.Join(dir, "af_heart.pt"),
		ZhWeights:     filepath.Join(dir, refspeech.KokoroChineseWeightsFile),
		ZhConfig:      filepath.Join(dir, "kokoro-zh", "config.json"),
		ZhVoice:       filepath.Join(dir, "kokoro-zh", "zf_001.pt"),
		WavLM:         filepath.Join(dir, "wavlm", "wavlm-base-plus.safetensors"),
	}
	models.Espeak = firstReferenceFile(dir, "espeak/model.safetensors", "espeak/wav2vec2-espeak.safetensors")
	models.EspeakConfig = firstReferenceFile(dir, "espeak/config.json")
	models.EspeakPreprocessor = firstReferenceFile(dir, "espeak/preprocessor_config.json")
	models.Whisper = firstReferenceFile(dir, "whisper/model.safetensors", "whisper/whisper-small.safetensors")
	models.WhisperConfig = firstReferenceFile(dir, "whisper/config.json")
	if data, err := os.ReadFile(filepath.Join(dir, "inference.json")); err == nil {
		var manifest struct {
			Encoders []string `json:"encoders"`
		}
		if json.Unmarshal(data, &manifest) == nil {
			models.ExternalEncoders = manifest.Encoders
		}
	}
	return models
}

func firstReferenceFile(dir string, names ...string) string {
	for _, name := range names {
		path := filepath.Join(dir, name)
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return path
		}
	}
	return ""
}

// ReferenceServiceは参照照合と音源の索引作成を受け持つServiceを返す。
func ReferenceService(dir string) (*refspeech.Service, error) {
	if dir == "" {
		return nil, fmt.Errorf("reference synthesis models are not installed in models/%s", ReferenceDir)
	}
	cacheDir, err := refspeech.DefaultCacheDir()
	if err != nil {
		return nil, err
	}
	return refspeech.Shared(ReferenceModels(dir), cacheDir), nil
}

// PrepareReferenceIndexStatusは音高と声色に合う索引を裏で準備し、作成中かどうかを返す。
func PrepareReferenceIndexStatus(dir string, bank *voicebank.Bank, tone, color, world string) (bool, error) {
	service, err := ReferenceService(dir)
	if err != nil {
		return false, err
	}
	status := service.PrepareStatus(bank.Root, color, referenceRecordings(bank, tone, color), world, tone)
	if status.State == refspeech.IndexFailed {
		return false, fmt.Errorf("reference index: %s", status.Error)
	}
	return status.State == refspeech.IndexBuilding, nil
}

// referenceRecordingsは索引に使う録音と、それを使う原音のoto.iniの範囲を返す。
func referenceRecordings(bank *voicebank.Bank, tone, color string) []speechpool.Entry {
	recordings := bank.ReferenceRecordings(tone, color)
	result := make([]speechpool.Entry, 0, len(recordings))
	for _, recording := range recordings {
		if _, err := os.Stat(recording.Path); err != nil {
			continue
		}
		file := speechpool.Entry{Path: recording.Path, Layer: speechpool.LayerRaw}
		for _, entry := range recording.Entries {
			file.Regions = append(file.Regions, speechpool.Region{Offset: entry.Offset, Blank: entry.Blank})
		}
		result = append(result, file)
	}
	return result
}

// ReferenceIndexProgressは索引の作成の進み具合を返す。
func ReferenceIndexProgress() refspeech.Progress {
	return refspeech.CurrentProgress()
}

// ReferenceIndexesは保存済みの索引を返す。
func ReferenceIndexes() ([]refspeech.IndexInfo, error) {
	dir, err := refspeech.DefaultCacheDir()
	if err != nil {
		return nil, err
	}
	return refspeech.ListIndexes(dir)
}

// DeleteReferenceIndexは保存済みの索引を名前で消す。
func DeleteReferenceIndex(name string) (bool, error) {
	dir, err := refspeech.DefaultCacheDir()
	if err != nil {
		return false, err
	}
	return refspeech.DeleteIndex(dir, name)
}

func CancelReferenceIndex(jobID string) bool {
	return refspeech.CancelIndexJob(jobID)
}

// referenceInputsは、言語に合う参照TTSを選び、モーラ長を話速に、抑揚の強さをF0の動きの幅に、
// 音高をF0の中心に直す。
func referenceInputs(cfg tts.Config, utterance linguistics.Utterance) (*refspeech.Service, refspeech.Provider, []refspeech.Piece, refspeech.Options, error) {
	if !refspeech.SupportsProviderLanguage(utterance.Language) {
		return nil, nil, nil, refspeech.Options{}, fmt.Errorf("reference synthesis is not available for %q", utterance.Language)
	}
	service, err := ReferenceService(cfg.ReferenceDir)
	if err != nil {
		return nil, nil, nil, refspeech.Options{}, err
	}
	provider, err := refspeech.NewProvider(utterance.Language, refspeech.ProviderConfig{
		Service:     service,
		LoadLexicon: refspeech.EnglishLexicon,
		Dictionary:  cfg.Dictionary,
	})
	if err != nil {
		return nil, nil, nil, refspeech.Options{}, err
	}
	options := refspeech.Options{
		Speed:      1,
		PitchScale: referencePitchScale(cfg),
	}
	if cfg.MoraDurationMS > 0 {
		options.Speed = float32(plan.DefaultMoraDurationMS / cfg.MoraDurationMS)
	}
	if frequency, ok := voicebank.ToneFrequency(cfg.Tone); ok {
		options.CenterHz = frequency
	}
	pieces, err := provider.Pieces(utterance)
	if err != nil {
		return nil, nil, nil, refspeech.Options{}, err
	}
	return service, provider, pieces, options, nil
}

func referencePitchScale(cfg tts.Config) float64 {
	if !cfg.ApplyPitch && !cfg.ProsodyPitchOnly {
		return 0
	}
	return cfg.IntonationStrength / settings.Number("intonation_strength")
}

func applyReferencePitch(cfg tts.Config, options *refspeech.Options, manual func(float64) float64, replace bool, planned []float64, unitCents map[int]float64) {
	pitchEnabled := cfg.ApplyPitch || cfg.ProsodyPitchOnly
	pitchScale := referencePitchScale(cfg)
	flat := !pitchEnabled || pitchScale <= 0
	if flat {
		options.PitchScale = 1
		options.ReplacePitch = true
		options.PitchCents = func(float64) float64 { return 0 }
	} else {
		options.PitchScale = pitchScale
		options.PitchCents = nil
		options.ReplacePitch = false
	}
	if pitchEnabled && manual != nil {
		options.PitchCents = manual
		if !flat {
			options.ReplacePitch = replace
		}
	}
	if !pitchEnabled {
		return
	}
	if pit := moraEnvelope(planned, unitCents, 0); pit != nil {
		manual := options.PitchCents
		options.PitchCents = func(ms float64) float64 {
			if manual != nil {
				return manual(ms) + pit(ms)
			}
			return pit(ms)
		}
	}
}

// referenceManualPitchは手動の抑揚を、最初のモーラの始まりからのミリ秒ごとのセントにする。
func referenceManualPitch(cfg tts.Config, reading string, morae []linguistics.Mora, durations []float64) (func(float64) float64, bool, error) {
	timings := make([]prosody.MoraTiming, len(morae))
	cursor := 0.0
	for i, d := range durations {
		timings[i] = prosody.MoraTiming{StartMS: cursor, DurationMS: d}
		cursor += d
	}
	contour, mode, err := tts.ResolveManualPitchCurve(cfg, reading, morae, timings, cursor)
	if err != nil || contour == nil {
		return nil, false, err
	}
	curve := &render.PitchCurve{FrameMS: contour.FrameMS, Cents: contour.Cents}
	return curve.CentsAt, mode == "replace", nil
}

// synthesizeReferenceは文を参照TTSで読み、音源のフレームで合成し直す。
func synthesizeReference(cfg tts.Config, bank *voicebank.Bank, utterance linguistics.Utterance) (*tts.Result, error) {
	morae := utterance.Morae
	language := utterance.Language
	phonemizerID := utterance.Phonemizer
	reading := utterance.Reading
	if err := plan.ValidateMoraDurations(morae, cfg.MoraDurationsMS); err != nil {
		return nil, err
	}
	ctx := cfg.Context
	if ctx == nil {
		ctx = context.Background()
	}
	log := cfg.Logf
	if log == nil {
		log = func(string) {}
	}
	started := time.Now()
	if surface := utterance.EffectiveReading(); surface != reading {
		log(fmt.Sprintf("参照の読み: %s", surface))
	}
	service, provider, pieces, options, err := referenceInputs(cfg, utterance)
	if err != nil {
		return nil, err
	}
	options.Logf = log
	log(fmt.Sprintf("参照TTS: %s（%d 記号）", provider.ID(), len(pieces)))
	unitCents, unitGain, unitPan, err := referenceUnitAdjustments(cfg, morae)
	if err != nil {
		return nil, err
	}
	refspeech.SetStage("参照音声を生成しています")
	defer refspeech.SetStage("")
	readStarted := time.Now()
	reference, err := provider.Read(pieces, options.Speed)
	if err != nil {
		return nil, fmt.Errorf("reference synthesis: %w", err)
	}
	rate := reference.SampleRate
	if rate <= 0 {
		rate = 24000
	}
	log(fmt.Sprintf("参照音声: %d Hz、%.2f 秒（生成 %d ms）",
		rate, float64(len(reference.Audio))/float64(rate), time.Since(readStarted).Milliseconds()))
	// 手動の長さがあれば、読み直さずに参照の時間軸を引き伸ばす。
	sourceDurations, planned, err := referenceTiming(cfg, provider, pieces, reference.Timing, utterance)
	if err != nil {
		return nil, fmt.Errorf("reference synthesis: %w", err)
	}
	if !slices.Equal(sourceDurations, planned) {
		options.Warp = refspeech.NewWarp(sourceDurations, planned)
		if options.Warp == nil {
			log("指定した長さを反映できませんでした")
		}
	}
	manualPitch, replacePitch, err := referenceManualPitch(cfg, reading, morae, planned)
	if err != nil {
		return nil, err
	}
	applyReferencePitch(cfg, &options, manualPitch, replacePitch, planned, unitCents)
	refspeech.SetStage("索引を準備しています")
	speech, err := service.SpeakReference(ctx, bank.Root, cfg.Color, referenceRecordings(bank, cfg.Tone, cfg.Color), cfg.WorldEnginePath, reference, options, cfg.Tone)
	if err != nil {
		return nil, fmt.Errorf("reference synthesis: %w", err)
	}
	durations := planned
	leading := speech.LeadingMS()
	pcm := tts.ApplyPan(referenceAudio(speech, durations, unitGain), moraPanSegments(morae, durations, unitPan, leading))
	pitchPoints := referenceMoraCents(speech.AutomaticF0, referenceCenterHz(speech.AutomaticF0), leading, morae, durations)
	if referencePitchScale(cfg) <= 0 {
		for index, mora := range morae {
			if !mora.Pause {
				pitchPoints[index] = 0
			}
		}
	}
	phoneTimings, moraTimings, preutterances := referencePhoneTimings(morae, durations)
	synthesisPlan := &plan.Plan{
		Version: plan.Version, Voicebank: bank.Root, Text: cfg.Text, Reading: reading,
		Language: language, Phonemizer: phonemizerID, Tone: cfg.Tone, Color: cfg.Color,
		SelectionMode: "reference", AliasPolicy: "reference", JoinCostMode: "none",
		LeadingMarginMS: leading, Morae: append([]linguistics.Mora(nil), morae...),
		PhoneTimings: phoneTimings, MoraTimings: moraTimings,
		DurationMS: float64(len(speech.Audio)) * 1000 / float64(speech.SampleRate),
	}
	result := &tts.Result{Voicebank: bank, Plan: synthesisPlan, Audio: pcm,
		MoraDurationsMS: durations, MoraPositionsMS: make([]float64, len(morae)),
		PitchPoints: pitchPoints}
	cursor := 0.0
	for index, mora := range morae {
		result.MoraPositionsMS[index] = cursor + durations[index]/2
		if !mora.Pause {
			synthesisPlan.Units = append(synthesisPlan.Units, plan.Unit{
				Position: index, Role: "mora", Mora: mora.Text, Alias: mora.Text,
				NoteStartMS: cursor, DurationMS: durations[index],
				PitchFactor: 1, EnergyFactor: 1, TimingScale: 1, IntonationFactor: 1, Pan: int(unitPan[index]),
				EffectivePreutteranceMS: preutterances[index], EffectiveConsonantMS: preutterances[index],
			})
		}
		cursor += durations[index]
	}
	log(fmt.Sprintf("合成: 合計 %.2f 秒", time.Since(started).Seconds()))
	return result, nil
}

// predictReferenceは、参照TTSの読みだけからモーラ長と抑揚を返す。音源は使わない。
// 手動のモーラ長があれば、その長さで読んだときの抑揚を返す。
func predictReference(cfg tts.Config, utterance linguistics.Utterance) (*tts.ProsodyPreview, error) {
	morae := utterance.Morae
	reading := utterance.Reading
	if err := plan.ValidateMoraDurations(morae, cfg.MoraDurationsMS); err != nil {
		return nil, err
	}
	_, provider, pieces, options, err := referenceInputs(cfg, utterance)
	if err != nil {
		return nil, fmt.Errorf("reference prosody: %w", err)
	}
	reference, err := provider.ReadProsody(pieces, options.Speed)
	if err != nil {
		return nil, fmt.Errorf("reference prosody: %w", err)
	}
	sourceDurations, durations, err := referenceTiming(cfg, provider, pieces, reference.Timing, utterance)
	if err != nil {
		return nil, fmt.Errorf("reference prosody: %w", err)
	}
	f0 := reference.ReferenceF0()
	leading := reference.LeadingMS()
	if !slices.Equal(sourceDurations, durations) {
		f0 = refspeech.WarpF0(refspeech.NewWarp(sourceDurations, durations), leading, f0)
	}
	center := referenceCenterHz(f0)
	result := &tts.ProsodyPreview{
		Reading: reading, Morae: append([]linguistics.Mora(nil), morae...), MoraDurationsMS: durations,
		MoraPositionsMS: make([]float64, len(morae)), PitchPoints: referenceMoraCents(f0, center, leading, morae, durations),
		FramePitchCurve: referencePitchCurve(f0, center, leading, options.PitchScale),
	}
	cursor := 0.0
	for index := range morae {
		result.MoraPositionsMS[index] = cursor + durations[index]/2
		result.PitchPoints[index] *= options.PitchScale
		cursor += durations[index]
	}
	return result, nil
}

// referenceMoraCentsは、モーラごとの有声のF0の平均を、centerからのセントで返す。休止は0。
// 区間がすべて無声なら、前後の有声区間をつないだ線の平均にして、ノートが線から離れないようにする。
func referenceMoraCents(f0 []float64, center, leadingMS float64, morae []linguistics.Mora, durations []float64) []float64 {
	points := make([]float64, len(morae))
	bridged := referencePitchCurve(f0, center, leadingMS, 1)
	cursor := 0.0
	for i, mora := range morae {
		start, end := cursor, cursor+durations[i]
		cursor = end
		if mora.Pause {
			continue
		}
		if cents, ok := referenceCentsBetween(f0, center, leadingMS+start, leadingMS+end); ok {
			points[i] = cents
		} else if bridged != nil {
			points[i] = bridged.CentsAt((start + end) / 2)
		}
	}
	return points
}

// referenceTimingは、参照・出力それぞれのモーラの長さを求める。
func referenceTiming(cfg tts.Config, provider refspeech.Provider, pieces []refspeech.Piece, timing refspeech.Timing, utterance linguistics.Utterance) (source []float64, target []float64, err error) {
	morae := utterance.Morae
	moraTokens := provider.AlignMoraTokens(pieces, timing, utterance)
	plans, err := buildPhonePlans(cfg, morae)
	if err != nil {
		return nil, nil, err
	}
	source = referenceMoraDurations(morae, moraTokens, timing, nil)
	stretch := len(plans) > 0 || slices.ContainsFunc(cfg.MoraDurationsMS, func(d float64) bool { return d > 0 })
	target = referencePlannedDurations(morae, moraTokens, timing, cfg.MoraDurationsMS,
		referencePhonePlans(morae, moraTokens, timing, cfg.MoraDurationsMS, plans), stretch)
	return source, target, nil
}

func referenceMoraDurations(morae []linguistics.Mora, moraTokens [][]int, timing refspeech.Timing, manual []float64) []float64 {
	natural := make([]float64, len(moraTokens))
	for i, tokens := range moraTokens {
		for _, token := range tokens {
			natural[i] += timing.MS(token)
		}
	}
	shareEmptyMorae(morae, natural)
	durations := natural
	for i := range durations {
		if value, ok := plan.ConfiguredMoraDuration(i, manual); ok {
			durations[i] = value
		}
	}
	return durations
}

// shareEmptyMoraeは、参照TTSが読まなかった音素（英語の towards の w など）で長さ0のモーラに、
// 同じ語の隣のモーラの長さを半分分ける。長さ0のままだと、ノートが見えず位置も決まらない。
func shareEmptyMorae(morae []linguistics.Mora, durations []float64) {
	for i := range durations {
		if durations[i] > 0 || i >= len(morae) || morae[i].Pause {
			continue
		}
		for _, j := range []int{i - 1, i + 1} {
			if j < 0 || j >= len(durations) || j >= len(morae) || durations[j] <= 0 ||
				morae[j].Pause || morae[j].WordIndex != morae[i].WordIndex {
				continue
			}
			durations[i] = durations[j] / 2
			durations[j] -= durations[i]
			break
		}
	}
}

// referencePlannedDurationsは、合成後の各モーラの長さを返す。
// 音素の指定があるモーラは、その合計長を使う。
// 参照TTSの休止は短いことがあるので、時間軸を伸縮するとき（stretch）は、手で指定されていない休止に下限を設ける。
// 伸縮しないときは参照の長さのままにして、音声とノートをずらさない。
func referencePlannedDurations(morae []linguistics.Mora, moraTokens [][]int, timing refspeech.Timing, manual []float64, plans []moraPhonePlan, stretch bool) []float64 {
	durations := referenceMoraDurations(morae, moraTokens, timing, manual)
	for i := range durations {
		if i < len(plans) && plans[i].total > 0 {
			durations[i] = plans[i].total
		}
		if stretch && i < len(morae) && morae[i].Pause {
			if _, ok := plan.ConfiguredMoraDuration(i, manual); !ok {
				durations[i] = math.Max(durations[i], referencePauseFloor(morae[i].PauseKind))
			}
		}
	}
	return durations
}

// referencePauseFloorは、休止の種類ごとの下限の長さを返す。
func referencePauseFloor(kind string) float64 {
	switch kind {
	case linguistics.PauseKindComma:
		return 150
	case linguistics.PauseKindPeriod, linguistics.PauseKindQuestion:
		return 250
	case linguistics.PauseKindEllipsis:
		return 350
	}
	return 150
}

// referencePitchCurveは、最初のモーラの始まりを0とするセントの曲線。無声区間は前後の有声区間を直線でつなぐ。
func referencePitchCurve(f0 []float64, center, leadingMS, scale float64) *render.PitchCurve {
	first := int(leadingMS / refspeech.F0FrameMS)
	if center <= 0 || first >= len(f0) {
		return nil
	}
	cents := make([]float64, len(f0)-first)
	last := -1
	for i := range cents {
		v := f0[first+i]
		if v <= 0 {
			continue
		}
		cents[i] = scale * 1200 * math.Log2(v/center)
		if last < 0 {
			for j := range i {
				cents[j] = cents[i]
			}
		} else {
			for j := last + 1; j < i; j++ {
				cents[j] = cents[last] + (cents[i]-cents[last])*float64(j-last)/float64(i-last)
			}
		}
		last = i
	}
	if last < 0 {
		return nil
	}
	for j := last + 1; j < len(cents); j++ {
		cents[j] = cents[last]
	}
	return &render.PitchCurve{FrameMS: refspeech.F0FrameMS, Cents: cents}
}

// referenceCenterHzは出力のF0の有声区間の中央値。
func referenceCenterHz(f0 []float64) float64 {
	var voiced []float64
	for _, v := range f0 {
		if v > 0 {
			voiced = append(voiced, v)
		}
	}
	if len(voiced) == 0 {
		return 0
	}
	sort.Float64s(voiced)
	return voiced[len(voiced)/2]
}

// referenceCentsBetweenはstartMSからendMSまでの有声区間の平均F0を、centerからのセントで返す。有声のフレームがなければ偽。
func referenceCentsBetween(f0 []float64, center, startMS, endMS float64) (float64, bool) {
	if center <= 0 {
		return 0, false
	}
	var sum float64
	count := 0
	for frame := int(startMS / refspeech.F0FrameMS); frame < int(endMS/refspeech.F0FrameMS) && frame < len(f0); frame++ {
		if frame >= 0 && f0[frame] > 0 {
			sum += math.Log2(f0[frame] / center)
			count++
		}
	}
	if count == 0 {
		return 0, false
	}
	return 1200 * sum / float64(count), true
}

// referencePhoneTimingsは、参照照合のモーラ長から音素境界を作る。
// モーラ内は言語の音素重みで配分し、子音の実効先行長も返す。
func referencePhoneTimings(morae []linguistics.Mora, durations []float64) ([]plan.PhoneTiming, []prosody.MoraTiming, []float64) {
	var phones []plan.PhoneTiming
	timings := make([]prosody.MoraTiming, len(morae))
	preutterances := make([]float64, len(morae))
	cursor := 0.0
	for index, mora := range morae {
		duration := 0.0
		if index < len(durations) {
			duration = math.Max(0, durations[index])
		}
		timings[index] = prosody.MoraTiming{StartMS: cursor, DurationMS: duration}
		if !mora.Pause {
			moraPhones := mora.Phones
			if len(moraPhones) == 0 {
				if mora.Consonant != "" && mora.Vowel != "n" && mora.Vowel != "cl" {
					moraPhones = append(moraPhones, linguistics.Phone{Symbol: mora.Consonant, Role: "onset"})
				}
				symbol := mora.Vowel
				if symbol == "" {
					symbol = mora.Text
				}
				if symbol != "" {
					moraPhones = append(moraPhones, linguistics.Phone{Symbol: symbol, Role: "nucleus"})
				}
			}
			if len(moraPhones) > 0 && duration > 0 {
				spans := linguistics.PhoneSpans(moraPhones, duration)
				phoneCursor := cursor
				leading := true
				for phoneIndex, phone := range moraPhones {
					phones = append(phones, plan.PhoneTiming{
						Position: index, Symbol: phone.Symbol, Role: phone.Role,
						StartMS: phoneCursor, DurationMS: spans[phoneIndex],
					})
					if leading && phone.Role != "nucleus" {
						preutterances[index] += spans[phoneIndex]
					} else {
						leading = false
					}
					phoneCursor += spans[phoneIndex]
				}
			}
		}
		cursor += duration
	}
	return phones, timings, preutterances
}

// referenceAudioは、合成した波形にモーラごとの音量を掛け、16ビットへ直す。
func referenceAudio(speech refspeech.Speech, durations []float64, unitGain map[int]float64) *wav.PCM {
	leading := speech.LeadingMS()
	// 拡張編集のVOLは、モーラの区間の音量に掛ける。
	if volume := moraEnvelope(durations, unitGain, 1); volume != nil {
		for i := range speech.Audio {
			speech.Audio[i] *= volume(float64(i)*1000/float64(speech.SampleRate) - leading)
		}
	}
	peak := 0.0
	for _, v := range speech.Audio {
		peak = math.Max(peak, math.Abs(v))
	}
	scale := 1.0
	if peak > 0.98 {
		scale = 0.98 / peak
	}
	pcm := &wav.PCM{SampleRate: speech.SampleRate, Channels: 1, Data: make([]int16, len(speech.Audio))}
	for i, v := range speech.Audio {
		pcm.Data[i] = int16(math.Round(math.Max(-1, math.Min(1, v*scale)) * 32767))
	}
	return pcm
}

// methodは、参照TTSの読み上げに近いフレームを音源から選んで合成する方式。
type method struct{}

func init() { tts.RegisterMethod(tts.MethodReferenceMatching, method{}) }

func (method) Languages() []string { return refspeech.Languages() }

func (method) Synthesize(cfg tts.Config, utterance linguistics.Utterance) (*tts.Result, error) {
	return synthesizeReference(cfg, cfg.Voicebank, utterance)
}

func (method) PredictProsody(cfg tts.Config, utterance linguistics.Utterance) (*tts.ProsodyPreview, error) {
	return predictReference(cfg, utterance)
}
