package native

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/yh2237/UtauTTS/internal/openutau"
	"github.com/yh2237/UtauTTS/internal/vvproj"
)

// VOICEVOXのプロジェクト(.vvproj)のトークだけを、UtauTTSの発話一覧と相互変換する。
//
// 対応の考え方:
//   - vvprojは「1件のトーク=1つの発話」。歌(song)は読み書きしない。
//   - 話者(VOICEVOXのstyleId)はUtauTTSの音源と対応しないため、読み込み時は
//     現在の音源を全件に使い、書き出し時はstyleId=0を書いてVOICEVOX側で選び直す。
//   - 速度はmora_duration_msの逆数で近似し、抑揚はintonationへそのまま入れる。
//     pitchScaleとvolumeScaleはUtauTTSに対応する値がないので落とす。

const (
	vvprojMaxMoraMS   = 1000
	vvprojMinMoraMS   = 20
	vvprojMaxPauseMS  = 3000
	vvprojMaxInton    = 2.0
	vvprojMinInton    = 0.0
	vvprojBasePitch   = 5.0
	vvprojPitchHeight = 10.0
)

type vvprojImportRequest struct {
	Path        string  `json:"path"`
	VoicebankID string  `json:"voicebank_id"`
	Language    string  `json:"language"`
	BaseMoraMS  float64 `json:"base_mora_ms"`
	BasePauseMS float64 `json:"base_pause_ms"`
}

// importVvprojはvvprojを読み、UtauTTSのプロジェクトJSONへ変換して返す。
func (e *Engine) importVvproj(data []byte) (any, error) {
	var request vvprojImportRequest
	if err := json.Unmarshal(data, &request); err != nil {
		return nil, fmt.Errorf("decode import vvproj request: %w", err)
	}
	if strings.TrimSpace(request.Path) == "" {
		return nil, errors.New("path is required")
	}
	raw, err := os.ReadFile(request.Path)
	if err != nil {
		return nil, fmt.Errorf("vvprojを読めません: %w", err)
	}
	document, err := vvproj.Parse(raw)
	if err != nil {
		return nil, err
	}
	language := request.Language
	if language == "" {
		language = "ja"
	}
	baseMora := request.BaseMoraMS
	if baseMora <= 0 {
		baseMora = 150
	}
	basePause := request.BasePauseMS
	if basePause <= 0 {
		basePause = 300
	}
	utterances := make([]any, 0, len(document.Items))
	for _, item := range document.Items {
		utterances = append(utterances, map[string]any{
			"text":              item.Text,
			"voicebank_id":      request.VoicebankID,
			"language":          language,
			"apply_pitch":       true,
			"mora_duration_ms":  scaledDuration(baseMora, item.SpeedScale, vvprojMinMoraMS, vvprojMaxMoraMS),
			"pause_duration_ms": scaledDuration(basePause, item.SpeedScale, 0, vvprojMaxPauseMS),
			"intonation":        clampFloat(item.IntonationScale, vvprojMinInton, vvprojMaxInton),
		})
	}
	project := map[string]any{
		"format":         "utautts-project",
		"format_version": 10,
		"utterances":     utterances,
		"selected_index": 0,
	}
	return map[string]any{
		"project":  project,
		"imported": len(utterances),
		"skipped":  document.Skipped,
	}, nil
}

type vvprojExportRequest struct {
	OutputPath string          `json:"output_path"`
	Project    json.RawMessage `json:"project"`
	BaseMoraMS float64         `json:"base_mora_ms"`
	AppVersion string          `json:"app_version"`
}

// exportVvprojは現在のプロジェクトをvvproj(talk)として書き出す。
func (e *Engine) exportVvproj(data []byte) (any, error) {
	var request vvprojExportRequest
	if err := json.Unmarshal(data, &request); err != nil {
		return nil, fmt.Errorf("decode export vvproj request: %w", err)
	}
	if strings.TrimSpace(request.OutputPath) == "" {
		return nil, errors.New("output_path is required")
	}
	if len(request.Project) == 0 {
		return nil, errors.New("project is required")
	}
	project, err := openutau.ParseUtauTTSProject(request.Project)
	if err != nil {
		return nil, err
	}
	baseMora := request.BaseMoraMS
	if baseMora <= 0 {
		baseMora = 150
	}
	items := make([]vvproj.Item, 0, len(project.Utterances))
	skipped := 0
	for _, utterance := range project.Utterances {
		text := strings.TrimSpace(utterance.Text)
		if text == "" {
			skipped++
			continue
		}
		items = append(items, vvprojItem(utterance, text, baseMora))
	}
	output, err := vvproj.Build(items, request.AppVersion)
	if err != nil {
		return nil, err
	}
	outputPath, err := filepath.Abs(request.OutputPath)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(outputPath, output, 0o644); err != nil {
		return nil, err
	}
	return map[string]any{"vvproj_path": outputPath, "exported": len(items), "skipped": skipped}, nil
}

// vvprojItemは1発話をvvprojの1件へ変換する。抑揚の山をアクセント核として近似する。
func vvprojItem(utterance openutau.UtauTTSUtterance, text string, baseMora float64) vvproj.Item {
	speed := 1.0
	if utterance.MoraDurationMS > 0 {
		speed = clampFloat(baseMora/utterance.MoraDurationMS, 0.25, 4)
	}
	item := vvproj.Item{
		Text:            text,
		StyleID:         0,
		SpeedScale:      speed,
		IntonationScale: clampFloat(utterance.Intonation, 0.5, vvprojMaxInton),
		VolumeScale:     1,
	}
	phrases := accentPhrases(utterance)
	item.AccentPhrases = phrases
	item.Kana = kana(phrases)
	return item
}

// accentPhrasesは解析キャッシュのモーラ列を、無音で区切ってアクセント句へ分ける。
func accentPhrases(utterance openutau.UtauTTSUtterance) []vvproj.AccentPhrase {
	morae := utterance.AnalysisCache.Morae
	phrases := make([]vvproj.AccentPhrase, 0, 2)
	var current []vvproj.Mora
	flush := func() {
		if len(current) == 0 {
			return
		}
		phrases = append(phrases, vvproj.AccentPhrase{
			Moras:  current,
			Accent: accentIndex(current),
		})
		current = nil
	}
	for index, mora := range morae {
		if mora.Pause {
			flush()
			if len(phrases) > 0 {
				pause := vvproj.Mora{Text: "、", Vowel: "pau", Pitch: vvprojBasePitch}
				phrases[len(phrases)-1].Pause = &pause
			}
			continue
		}
		current = append(current, vvproj.Mora{
			Text:      moraName(mora),
			Consonant: mora.Consonant,
			Vowel:     mora.Vowel,
			Pitch:     moraPitch(utterance, index),
		})
	}
	flush()
	if len(phrases) == 0 {
		// 解析前の発話でも、テキストだけはVOICEVOX側で解析し直せる形で残す。
		phrases = append(phrases, vvproj.AccentPhrase{
			Moras: []vvproj.Mora{{Text: utterance.Text, Vowel: "a", Pitch: vvprojBasePitch}},
		})
	}
	return phrases
}

// moraNameはVOICEVOXのモーラ表記(カタカナ)へ寄せる。カナが無ければ読みを使う。
func moraName(mora openutau.UtauTTSMora) string {
	if text := strings.TrimSpace(mora.Mora); text != "" {
		return text
	}
	return mora.Consonant + mora.Vowel
}

// moraPitchはモーラ単位のピッチ(cent)をVOICEVOXの半音表現へ移す。
func moraPitch(utterance openutau.UtauTTSUtterance, index int) float64 {
	cents := 0.0
	if index < len(utterance.PitchPoints) {
		cents = utterance.PitchPoints[index]
	}
	return clampFloat(vvprojBasePitch+cents/100, 0, vvprojPitchHeight)
}

// accentIndexは最も高いモーラをアクセント核とみなす(1始まり)。
func accentIndex(morae []vvproj.Mora) int {
	if len(morae) <= 1 {
		return 0
	}
	best, bestPitch := 0, math.Inf(-1)
	for index, mora := range morae {
		if mora.Pitch > bestPitch {
			best, bestPitch = index, mora.Pitch
		}
	}
	return best + 1
}

// kanaはVOICEVOXのkana表記(アクセント境界は')を組み立てる。
func kana(phrases []vvproj.AccentPhrase) string {
	var builder strings.Builder
	for _, phrase := range phrases {
		for index, mora := range phrase.Moras {
			builder.WriteString(mora.Text)
			if phrase.Accent > 0 && index == phrase.Accent-1 {
				builder.WriteByte('\'')
			}
		}
		if phrase.Pause != nil {
			builder.WriteString("、")
		}
	}
	return builder.String()
}

func scaledDuration(base, scale float64, minimum, maximum float64) float64 {
	if scale <= 0 {
		scale = 1
	}
	return math.Round(clampFloat(base/scale, minimum, maximum))
}

func clampFloat(value, minimum, maximum float64) float64 {
	if math.IsNaN(value) {
		return minimum
	}
	return math.Min(math.Max(value, minimum), maximum)
}
