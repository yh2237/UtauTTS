package plan

import "github.com/yh2237/UtauTTS/internal/linguistics"

// 句読点の種類と発話末の位置に応じて休止長を調整する。
const (
	pauseContextMinFactor      = 0.4
	pauseContextMaxFactor      = 2.5
	pauseContextMaxStrength    = 2.0
	pauseContextFinalFactor    = 1.1
	pauseContextCommaFactor    = 0.7
	pauseContextPeriodFactor   = 1.0
	pauseContextQuestionFactor = 1.15
	pauseContextEllipsisFactor = 1.3
	pauseContextNeutralFactor  = 1.0
)

type PauseContext struct {
	Enabled bool
	// 0は既定1.0、負値は恒等。
	Strength float64
	// Innerは文の途中の休止の倍率。ない種類は共通の倍率を使う。
	Inner map[string]float64
}

// Factorは休止長の倍率を返す。無効時と負の強度は1倍。
func (c PauseContext) Factor(morae []linguistics.Mora, position int) float64 {
	if !c.Enabled || position < 0 || position >= len(morae) {
		return 1
	}
	strength := c.Strength
	if strength == 0 {
		strength = 1
	}
	if strength < 0 {
		return 1
	}
	if strength > pauseContextMaxStrength {
		strength = pauseContextMaxStrength
	}
	kind := morae[position].PauseKind
	factor := pauseKindFactor(kind)
	if IsUtteranceFinalMora(morae, position) {
		factor *= pauseContextFinalFactor
	} else if inner, ok := c.Inner[kind]; ok {
		factor = inner
	}
	factor = 1 + (factor-1)*strength
	return clampPauseContextFactor(factor)
}

func pauseKindFactor(kind string) float64 {
	switch kind {
	case linguistics.PauseKindComma:
		return pauseContextCommaFactor
	case linguistics.PauseKindPeriod:
		return pauseContextPeriodFactor
	case linguistics.PauseKindQuestion:
		return pauseContextQuestionFactor
	case linguistics.PauseKindEllipsis:
		return pauseContextEllipsisFactor
	default:
		return pauseContextNeutralFactor
	}
}

// IsUtteranceFinalMoraは指定位置より後ろが休止だけかを返す。
func IsUtteranceFinalMora(morae []linguistics.Mora, position int) bool {
	for index := position + 1; index < len(morae); index++ {
		if !morae[index].Pause {
			return false
		}
	}
	return true
}

func clampPauseContextFactor(factor float64) float64 {
	if factor < pauseContextMinFactor {
		return pauseContextMinFactor
	}
	if factor > pauseContextMaxFactor {
		return pauseContextMaxFactor
	}
	return factor
}
