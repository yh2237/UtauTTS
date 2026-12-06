// Package vvprojはVOICEVOXのプロジェクトファイル(.vvproj)のうち、
// トーク(talk)のaudioItemsだけを読み書きする。歌唱(song)は扱わない。
package vvproj

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
)

// DefaultAppVersionは書き出すvvprojが対応するVOICEVOXの版。
// 本アプリの版ではなく、ファイル構造の版を表す。
const DefaultAppVersion = "0.25.2"

// 書き出すqueryの既定値。VOICEVOXのAudioQueryの初期値に合わせる。
const (
	defaultPrePhonemeLength  = 0.1
	defaultPostPhonemeLength = 0.1
	defaultSamplingRate      = 24000
)

// Moraは1モーラ。Vowelは母音記号、Consonantは子音記号(無ければ空)。
type Mora struct {
	Text            string
	Consonant       string
	ConsonantLength float64
	Vowel           string
	VowelLength     float64
	Pitch           float64
}

// AccentPhraseはアクセント句。Accentはアクセント核のモーラ番号。
type AccentPhrase struct {
	Moras           []Mora
	Accent          int
	IsInterrogative bool
	Pause           *Mora
}

// Itemはトーク1件分。読み込み時に使う値と、書き出し時に使う値を共用する。
type Item struct {
	Text            string
	StyleID         int // -1は未指定
	SpeedScale      float64
	PitchScale      float64
	IntonationScale float64
	VolumeScale     float64
	AccentPhrases   []AccentPhrase
	Kana            string
}

// Documentは読み込んだトーク全体。Skippedは本文が空で飛ばした件数。
type Document struct {
	Items   []Item
	Skipped int
}

type rawDocument struct {
	Talk *rawTalk `json:"talk"`
	rawTalk
}

type rawTalk struct {
	AudioKeys  []string           `json:"audioKeys"`
	AudioItems map[string]rawItem `json:"audioItems"`
}

type rawItem struct {
	Text  string    `json:"text"`
	Voice *rawVoice `json:"voice"`
	Query *rawQuery `json:"query"`
	Style int       `json:"styleId"`
}

type rawVoice struct {
	StyleID int `json:"styleId"`
}

type rawQuery struct {
	AccentPhrases   []rawPhrase `json:"accentPhrases"`
	SpeedScale      *float64    `json:"speedScale"`
	PitchScale      *float64    `json:"pitchScale"`
	IntonationScale *float64    `json:"intonationScale"`
	VolumeScale     *float64    `json:"volumeScale"`
	Kana            string      `json:"kana"`
}

type rawPhrase struct {
	Moras           []rawMora `json:"moras"`
	Accent          int       `json:"accent"`
	IsInterrogative bool      `json:"isInterrogative"`
	PauseMora       *rawMora  `json:"pauseMora"`
}

type rawMora struct {
	Text            string  `json:"text"`
	Consonant       string  `json:"consonant"`
	ConsonantLength float64 `json:"consonantLength"`
	Vowel           string  `json:"vowel"`
	VowelLength     float64 `json:"vowelLength"`
	Pitch           float64 `json:"pitch"`
}

// ParseはvvprojのJSONからトークのaudioItemsを読み出す。
// 新しい構造(talk配下)と、古い構造(最上位にaudioKeys/audioItems)の両方を受ける。
func Parse(data []byte) (*Document, error) {
	var raw rawDocument
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("vvprojを解析できません: %w", err)
	}
	talk := raw.Talk
	container := rawTalk{AudioKeys: raw.AudioKeys, AudioItems: raw.AudioItems}
	if talk != nil {
		container = *talk
	}
	if len(container.AudioItems) == 0 {
		return nil, errors.New("talkのaudioItemsがないため、VOICEVOXのトークプロジェクトとして読めません")
	}
	document := &Document{Items: make([]Item, 0, len(container.AudioItems))}
	for _, key := range orderedKeys(container) {
		entry, ok := container.AudioItems[key]
		if !ok {
			continue
		}
		text := strings.TrimSpace(entry.Text)
		if text == "" {
			document.Skipped++
			continue
		}
		document.Items = append(document.Items, entry.item(text))
	}
	if len(document.Items) == 0 {
		return nil, errors.New("読み込めるトークが1件もありません")
	}
	return document, nil
}

// orderedKeysはaudioKeysの順を優先し、無い・食い違う場合はオブジェクトの並びに任せる。
func orderedKeys(talk rawTalk) []string {
	keys := make([]string, 0, len(talk.AudioItems))
	seen := make(map[string]bool, len(talk.AudioItems))
	for _, key := range talk.AudioKeys {
		if _, ok := talk.AudioItems[key]; ok && !seen[key] {
			keys = append(keys, key)
			seen[key] = true
		}
	}
	if len(keys) == len(talk.AudioItems) {
		return keys
	}
	for key := range talk.AudioItems {
		if !seen[key] {
			keys = append(keys, key)
		}
	}
	return keys
}

func (entry rawItem) item(text string) Item {
	item := Item{
		Text:            text,
		StyleID:         -1,
		SpeedScale:      1,
		IntonationScale: 1,
		VolumeScale:     1,
	}
	if entry.Voice != nil && entry.Voice.StyleID >= 0 {
		item.StyleID = entry.Voice.StyleID
	} else if entry.Style >= 0 {
		item.StyleID = entry.Style
	}
	if entry.Query == nil {
		return item
	}
	query := entry.Query
	if query.SpeedScale != nil {
		item.SpeedScale = scaleOr(*query.SpeedScale, 1)
	}
	if query.PitchScale != nil {
		item.PitchScale = *query.PitchScale
	}
	if query.IntonationScale != nil {
		item.IntonationScale = scaleOr(*query.IntonationScale, 1)
	}
	if query.VolumeScale != nil {
		item.VolumeScale = scaleOr(*query.VolumeScale, 1)
	}
	item.Kana = query.Kana
	for _, phrase := range query.AccentPhrases {
		item.AccentPhrases = append(item.AccentPhrases, phrase.accentPhrase())
	}
	return item
}

// scaleOrは0以下の倍率を既定値へ戻す。VOICEVOX側で0が入っていても破綻させない。
func scaleOr(value, fallback float64) float64 {
	if math.IsNaN(value) || value <= 0 {
		return fallback
	}
	return value
}

func (phrase rawPhrase) accentPhrase() AccentPhrase {
	out := AccentPhrase{Accent: phrase.Accent, IsInterrogative: phrase.IsInterrogative}
	for _, mora := range phrase.Moras {
		out.Moras = append(out.Moras, mora.mora())
	}
	if phrase.PauseMora != nil {
		pause := phrase.PauseMora.mora()
		out.Pause = &pause
	}
	return out
}

func (mora rawMora) mora() Mora {
	return Mora{
		Text:            mora.Text,
		Consonant:       mora.Consonant,
		ConsonantLength: mora.ConsonantLength,
		Vowel:           mora.Vowel,
		VowelLength:     mora.VowelLength,
		Pitch:           mora.Pitch,
	}
}

// Buildはトーク1件以上を持つvvprojを組み立てる。
// 歌唱のsongは空のまま入れる(VOICEVOX側でトーク専用として開けるようにするため)。
func Build(items []Item, appVersion string) ([]byte, error) {
	if len(items) == 0 {
		return nil, errors.New("書き出すトークがありません")
	}
	if appVersion == "" {
		appVersion = DefaultAppVersion
	}
	keys := make([]string, 0, len(items))
	audioItems := make(map[string]any, len(items))
	for index := range items {
		key := uuidLike(index)
		keys = append(keys, key)
		audioItems[key] = items[index].mapValue()
	}
	document := map[string]any{
		"appVersion": appVersion,
		"talk": map[string]any{
			"audioKeys":  keys,
			"audioItems": audioItems,
		},
		"song": map[string]any{
			"tpqn":           480,
			"tempos":         []any{},
			"timeSignatures": []any{},
			"tracks":         map[string]any{},
			"trackOrder":     []any{},
		},
	}
	data, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("vvprojを組み立てられません: %w", err)
	}
	return append(data, '\n'), nil
}

func (item Item) mapValue() map[string]any {
	styleID := item.StyleID
	if styleID < 0 {
		styleID = 0
	}
	return map[string]any{
		"text": item.Text,
		"voice": map[string]any{
			"engineId":  "",
			"speakerId": "",
			"styleId":   styleID,
		},
		"query": item.queryValue(),
	}
}

func (item Item) queryValue() map[string]any {
	phrases := make([]any, 0, len(item.AccentPhrases))
	for _, phrase := range item.AccentPhrases {
		phrases = append(phrases, phrase.mapValue())
	}
	query := map[string]any{
		"accentPhrases":      phrases,
		"speedScale":         scaleOr(item.SpeedScale, 1),
		"pitchScale":         item.PitchScale,
		"intonationScale":    scaleOr(item.IntonationScale, 1),
		"volumeScale":        scaleOr(item.VolumeScale, 1),
		"prePhonemeLength":   defaultPrePhonemeLength,
		"postPhonemeLength":  defaultPostPhonemeLength,
		"outputSamplingRate": defaultSamplingRate,
		"outputStereo":       false,
		"pauseLength":        nil,
		"pauseLengthScale":   1.0,
	}
	if item.Kana != "" {
		query["kana"] = item.Kana
	}
	return query
}

func (phrase AccentPhrase) mapValue() map[string]any {
	moras := make([]any, 0, len(phrase.Moras))
	for _, mora := range phrase.Moras {
		moras = append(moras, mora.mapValue())
	}
	value := map[string]any{
		"moras":           moras,
		"accent":          phrase.Accent,
		"isInterrogative": phrase.IsInterrogative,
	}
	if phrase.Pause != nil {
		value["pauseMora"] = phrase.Pause.mapValue()
	}
	return value
}

func (mora Mora) mapValue() map[string]any {
	value := map[string]any{
		"text":        mora.Text,
		"vowel":       mora.Vowel,
		"vowelLength": mora.VowelLength,
		"pitch":       mora.Pitch,
	}
	if mora.Consonant != "" {
		value["consonant"] = mora.Consonant
		value["consonantLength"] = mora.ConsonantLength
	}
	return value
}

// uuidLikeはVOICEVOXと同じくキーにUUID風の文字列を使う。値は毎回作り直す必要がないので決定的に作る。
func uuidLike(index int) string {
	const template = "00000000-0000-4000-8000-%012d"
	return fmt.Sprintf(template, index)
}
