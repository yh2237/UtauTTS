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

// PauseContextFactorは合成と同じ規則の休止長の倍率（音源を読まないプレビュー用）。
func PauseContextFactor(morae []linguistics.Mora, position int, enabled bool, strength float64) float64 {
	return pauseContextFactor(morae, position, Config{PauseContext: enabled, PauseContextStrength: strength})
}

// 無効時と負の強度は1倍。
func pauseContextFactor(morae []linguistics.Mora, position int, cfg Config) float64 {
	if !cfg.PauseContext {
		return 1
	}
	strength := cfg.PauseContextStrength
	if strength == 0 {
		strength = 1
	}
	if strength < 0 {
		return 1
	}
	if strength > pauseContextMaxStrength {
		strength = pauseContextMaxStrength
	}
	kind := linguistics.PauseKindOther
	if position >= 0 && position < len(morae) {
		kind = morae[position].PauseKind
	}
	factor := pauseKindFactor(kind)
	if IsUtteranceFinalMora(morae, position) {
		factor *= pauseContextFinalFactor
	} else if position >= 0 && position < len(morae) && morae[position].Language == linguistics.LanguageEnglish {
		switch kind {
		case linguistics.PauseKindComma:
			factor = 1
		case linguistics.PauseKindPeriod, linguistics.PauseKindQuestion:
			factor = 2
		}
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
