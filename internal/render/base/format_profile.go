package base

import "github.com/yh2237/UtauTTS/internal/plan"

type FormatProfile struct {
	Name                      string
	MinMoraOverlapRatio       float64
	MinTransitionOverlapRatio float64
	ProtectStops              bool
}

var formatProfiles = map[string]FormatProfile{
	"en-vccv": {
		Name:                      "en-vccv",
		MinMoraOverlapRatio:       0,
		MinTransitionOverlapRatio: 0,
		ProtectStops:              true,
	},
	"en-delta": {
		Name:                      "en-delta",
		MinMoraOverlapRatio:       0.46,
		MinTransitionOverlapRatio: 0.54,
		ProtectStops:              true,
	},
	"en-arpasing": {
		Name:                      "en-arpasing",
		MinMoraOverlapRatio:       0.50,
		MinTransitionOverlapRatio: 0.50,
		ProtectStops:              true,
	},
	"en-cv": {
		Name:                      "en-cv",
		MinMoraOverlapRatio:       0.74,
		MinTransitionOverlapRatio: 0.60,
		ProtectStops:              true,
	},
}

func FormatProfileFor(p *plan.Plan) FormatProfile {
	if p == nil {
		return FormatProfile{}
	}
	if fp, ok := formatProfiles[p.Phonemizer]; ok {
		return fp
	}
	return FormatProfile{}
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
	if fp.ProtectStops && u.Role == "mora" && SingleCVProtectedOnset(p, *u) {
		return
	}
	if minOvl := u.PreutteranceMS * minRatio; u.OverlapMS < minOvl {
		u.OverlapMS = minOvl
	}
}
