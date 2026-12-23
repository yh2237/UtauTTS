package base

import (
	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/plan"
)

type FormatProfile struct {
	MinMoraOverlapRatio       float64
	MinTransitionOverlapRatio float64
	// ContinuousMixは連続音のつなぎ目をなめらかに混ぜる。単独音の計画では使わない。
	ContinuousMix bool
	// 閉鎖音の立ち上がりを残す、測定の信頼度の下限。
	StopTransientFloor    float64
	VCVStopTransientFloor float64
	ShapeWordEnd          bool
	FitConsonant          bool
	StretchDiphthong      bool
	SkipLeadingSilence    bool
	HalveAfterObstruent   bool
}

var formatProfiles = map[string]FormatProfile{
	linguistics.PhonemizerJapanese: {
		ContinuousMix: true,
		// 過剰な補強を避けるため、下限を高めにする。
		StopTransientFloor: 0.65, VCVStopTransientFloor: 0.70,
	},
	linguistics.PhonemizerEnglishVCCV: {
		StopTransientFloor: 0.50, VCVStopTransientFloor: 0.50,
	},
	linguistics.PhonemizerEnglishDelta: {
		MinMoraOverlapRatio: 0.46, MinTransitionOverlapRatio: 0.54,
		StopTransientFloor: 0.50, VCVStopTransientFloor: 0.50,
	},
	linguistics.PhonemizerEnglish: {
		MinMoraOverlapRatio: 0.50, MinTransitionOverlapRatio: 0.50,
		StopTransientFloor: 0.50, VCVStopTransientFloor: 0.50,
		ShapeWordEnd: true, FitConsonant: true,
	},
	linguistics.PhonemizerEnglishCV: {
		MinMoraOverlapRatio: 0.74, MinTransitionOverlapRatio: 0.60,
		StopTransientFloor: 0.50, VCVStopTransientFloor: 0.50,
		ShapeWordEnd: true, FitConsonant: true,
		StretchDiphthong: true, SkipLeadingSilence: true, HalveAfterObstruent: true,
	},
}

func FormatProfileFor(p *plan.Plan) FormatProfile {
	if p == nil {
		return FormatProfile{}
	}
	name := p.Phonemizer
	if name == "" && (p.Language == "" || p.Language == linguistics.LanguageJapanese) {
		name = linguistics.PhonemizerJapanese
	}
	profile, ok := formatProfiles[name]
	if !ok {
		profile = FormatProfile{StopTransientFloor: .5, VCVStopTransientFloor: .5}
	}
	profile.ContinuousMix = profile.ContinuousMix && !p.SingleCV
	return profile
}

func (fp FormatProfile) ApplyUnitOverlap(p *plan.Plan, u *plan.Unit) {
	if u == nil || u.Silent || u.PreutteranceMS <= 0 {
		return
	}
	var minRatio float64
	switch u.Role {
	case "mora":
		minRatio = fp.MinMoraOverlapRatio
	case "transition":
		minRatio = fp.MinTransitionOverlapRatio
	default:
		return
	}
	if minRatio <= 0 {
		return
	}
	if u.Role == "mora" && SingleCVProtectedOnset(p, *u) {
		return
	}
	if minOvl := u.PreutteranceMS * minRatio; u.OverlapMS < minOvl {
		u.OverlapMS = minOvl
	}
}
