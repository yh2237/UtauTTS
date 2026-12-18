package refspeech

import (
	"fmt"
	"strings"
	"sync"

	"github.com/yh2237/UtauIDX/encoder"
	"github.com/yh2237/UtauIDX/index"
	"github.com/yh2237/UtauIDX/vocoder"
	"github.com/yh2237/UtauTTS/internal/kokoro"
	"github.com/yh2237/gograd/torchrng"
)

const (
	F0FrameMS             = index.WorldFrameMS
	DurationUnitMS        = 25.0
	kokoroRate            = 24000
	kokoroF0FrameMS       = 12.5
	kokoroSamplesPerToken = 600
	kokoroSeed            = 0
	kokoroAudioLeadMS     = 50.0
)

type Models struct {
	KokoroWeights      string
	KokoroConfig       string
	KokoroVoice        string
	ZhWeights          string
	ZhConfig           string
	ZhVoice            string
	SharedVoices       map[string]string
	WavLM              string
	Espeak             string
	EspeakConfig       string
	EspeakPreprocessor string
	Whisper            string
	WhisperConfig      string
	ExternalEncoders   []string
}

const (
	kokoroEnglish    = "kokoro-en"
	kokoroChinese    = "kokoro-zh"
	kokoroSpanish    = "kokoro-es"
	kokoroPortuguese = "kokoro-pt"
)

type voiceSet struct {
	model *kokoro.Model
	voice *kokoro.Voice
	// modelNameとvoiceNameは、推論を外に頼むときに渡すファイル名。
	modelName, voiceName string
}

type Engine struct {
	voices        map[string]*voiceSet
	registry      *encoder.Registry
	external      bool
	externalStore *encoder.ExternalStore

	readsMu sync.Mutex
	reads   []*cachedRead
	pending map[string]Reference

	featuresMu sync.Mutex
	prefetched map[string]bool
}

type cachedRead struct {
	key       string
	reference Reference
	prosody   *kokoro.Prosody
}

const cachedReads = 8

func Open(models Models) (engine *Engine, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			engine, err = nil, fmt.Errorf("参照照合のモデルを読み込めませんでした: %v", recovered)
		}
	}()
	if externalInference {
		return openExternal(models)
	}

	voices := map[string]*voiceSet{}
	english, err := loadVoiceSet(kokoroEnglish, models.KokoroWeights, models.KokoroConfig, models.KokoroVoice)
	if err != nil {
		return nil, err
	}
	voices[kokoroEnglish] = english
	for id, path := range models.SharedVoices {
		voice, err := kokoro.LoadVoice(path)
		if err != nil {
			return nil, fmt.Errorf("load Kokoro voice (%s): %w", id, err)
		}
		voices[id] = &voiceSet{model: english.model, voice: voice}
	}
	if models.ZhWeights != "" && models.ZhConfig != "" && models.ZhVoice != "" {
		chinese, err := loadVoiceSet(kokoroChinese, models.ZhWeights, models.ZhConfig, models.ZhVoice)
		if err != nil {
			return nil, err
		}
		voices[kokoroChinese] = chinese
	}
	reg, err := loadEncoders(models)
	if err != nil {
		return nil, err
	}
	return &Engine{voices: voices, registry: reg, pending: map[string]Reference{}, prefetched: map[string]bool{}}, nil
}

// loadVoiceSetは、1つのKokoroのモデルと声を読む。
func loadVoiceSet(id, weights, config, voicePath string) (*voiceSet, error) {
	model, err := kokoro.Load(weights, config)
	if err != nil {
		return nil, fmt.Errorf("load Kokoro (%s): %w", id, err)
	}
	voice, err := kokoro.LoadVoice(voicePath)
	if err != nil {
		return nil, fmt.Errorf("load Kokoro voice (%s): %w", id, err)
	}
	return &voiceSet{model: model, voice: voice}, nil
}

// voiceSetForは、参照TTSのIDに対応するモデルと声を返す。
func (e *Engine) voiceSetFor(id string) (*voiceSet, error) {
	if id == "" {
		id = kokoroEnglish
	}
	set := e.voices[id]
	if set == nil {
		return nil, fmt.Errorf("reference TTS %q is not installed", id)
	}
	return set, nil
}

type Options struct {
	// SpeedはKokoroの話速。1が標準。
	Speed float32
	// Warpは参照の時間軸を出力の時間軸へ引き伸ばす対応。nilなら参照の時間軸のまま。
	Warp *Warp
	// CenterHzは出力のF0の中心。0なら音源のF0の中央値。
	CenterHz float64
	// PitchScaleはKokoroのF0の動きを何倍にするか。
	PitchScale float64
	// PitchCentsは、最初の記号の始まりからのミリ秒ごとに、出力のF0へ足すセント。nilなら足さない。
	PitchCents func(ms float64) float64
	// ReplacePitchなら、PitchCentsをF0の中心からのセントとして、KokoroのF0の動きの代わりに使う。
	ReplacePitch bool
	// Logfは合成の途中経過を伝える。nilなら何も伝えない。
	Logf func(string)
}

// TimingはKokoroの入力記号（先頭と末尾の境界記号を含む）ごとの長さ。
type Timing struct {
	// Durationsは記号ごとの長さ（600サンプル単位）。
	Durations []int
	// PieceTokensは音素列の断片ごとの記号の範囲（Durationsの添字、終わりを含まない）。
	PieceTokens [][2]int
}

func (t Timing) MS(token int) float64 { return float64(t.Durations[token]) * DurationUnitMS }

// LeadingMSは、音声の中で最初のモーラが始まる時刻。
// Kokoroの音声は記号の長さを並べた時刻より約50ms早く鳴るため、先頭の境界記号の長さから差し引く
// （日本語・英語、話速によらない。強制整列で測った）。
func (t Timing) LeadingMS() float64 {
	if len(t.Durations) == 0 {
		return 0
	}
	return max(0, t.MS(0)-kokoroAudioLeadMS)
}

type Speech struct {
	Audio      []float64
	SampleRate int
	Timing
	// F0は出力のF0（Hz、F0FrameMSごと、0は無声）。AutomaticF0は手動の抑揚を足す前のF0。
	F0, AutomaticF0 []float64
}

// ReferenceはKokoroの読み。
type Reference struct {
	// Audioは24kHzの音声（ReadProsodyではnil）。F0はKokoroの内部のF0（12.5msごと、Hz）。
	Audio []float32
	F0    []float32
	Timing
	// SampleRateはAudioの標本化周波数。0なら24kHz。
	SampleRate int
	// Keyは同じ読みを見分けるための値。特徴量の使い回しに使う（中身は問わない）。
	Key string
}

// ReferenceF0は参照のF0を、有声区間を約20msでなめらかにしてF0FrameMSごとにする（0は無声）。
func (r Reference) ReferenceF0() []float64 {
	samples := 0
	for _, d := range r.Durations {
		samples += d * kokoroSamplesPerToken
	}
	frames := samples * 1000 / kokoroRate / int(index.FrameMS)
	return vocoder.ReferenceF0(r.F0, kokoroF0FrameMS, frames)
}

// Readは音素列を参照TTSで読む。返す値は書き換えない。
func (e *Engine) Read(id string, pieces []Piece, speed float32) (Reference, error) {
	return e.read(id, pieces, speed, true)
}

// readKeyは、Kokoroの読みと、その音声から作る特徴量を使い回すためのキー。
func readKey(id string, symbols []string, speed float32) string {
	return fmt.Sprint(id, "\x02", strings.Join(symbols, "\x00"), "\x01", speed)
}

func (e *Engine) ReadProsody(id string, pieces []Piece, speed float32) (Reference, error) {
	return e.read(id, pieces, speed, false)
}

func (e *Engine) read(id string, pieces []Piece, speed float32, withAudio bool) (Reference, error) {
	set, err := e.voiceSetFor(id)
	if err != nil {
		return Reference{}, err
	}
	var phonemes strings.Builder
	symbols := make([]string, len(pieces))
	for i, piece := range pieces {
		phonemes.WriteString(piece.Symbols)
		symbols[i] = piece.Symbols
	}
	if speed <= 0 {
		speed = 1
	}
	key := readKey(id, symbols, speed)
	e.readsMu.Lock()
	var entry *cachedRead
	for _, cached := range e.reads {
		if cached.key == key {
			entry = cached
		}
	}
	e.readsMu.Unlock()
	if entry == nil && e.external {
		skeleton := Reference{SampleRate: kokoroRate, Key: key, Timing: Timing{PieceTokens: pieceTokens(set.model, pieces)}}
		return Reference{}, e.readJob(set, key, phonemes.String(), speed, nil, withAudio, skeleton)
	}
	if entry == nil {
		prosody, err := set.model.ReadProsody(phonemes.String(), set.voice, speed, nil)
		if err != nil {
			return Reference{}, err
		}
		entry = &cachedRead{key: key, prosody: prosody, reference: Reference{F0: prosody.F0, SampleRate: kokoroRate, Key: key,
			Timing: Timing{Durations: prosody.Durations, PieceTokens: pieceTokens(set.model, pieces)}}}
		e.readsMu.Lock()
		e.reads = append(e.reads, entry)
		if len(e.reads) > cachedReads {
			e.reads = e.reads[1:]
		}
		e.readsMu.Unlock()
	}
	e.readsMu.Lock()
	reference := entry.reference
	e.readsMu.Unlock()
	if !withAudio {
		reference.Audio = nil
		return reference, nil
	}
	if reference.Audio != nil {
		return reference, nil
	}
	if e.external {
		return Reference{}, e.readJob(set, key, phonemes.String(), speed, reference.Durations, true, reference)
	}
	audio, err := set.model.Decode(entry.prosody, torchrng.New(kokoroSeed))
	if err != nil {
		return Reference{}, err
	}
	e.readsMu.Lock()
	entry.reference.Audio = audio
	reference = entry.reference
	e.readsMu.Unlock()
	return reference, nil
}

func (e *Engine) Close() error {
	if e == nil || e.registry == nil {
		return nil
	}
	registry := e.registry
	e.registry = nil
	return registry.Close()
}

// pieceTokensは、区切りごとの記号の範囲（先頭の0を数えた位置）を返す。
func pieceTokens(model *kokoro.Model, pieces []Piece) [][2]int {
	spans := make([][2]int, len(pieces))
	token := 1
	for i, piece := range pieces {
		start := token
		token += len(model.Tokens(piece.Symbols))
		spans[i] = [2]int{start, token}
	}
	return spans
}
