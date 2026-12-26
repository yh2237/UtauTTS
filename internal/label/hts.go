package label

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/render"
)

const htkTicksPerMillisecond = 10000.0

type anchor struct {
	startMS float64
	phone   string
}

// 時刻は合成済みWAV基準。
func HTS(rendered *render.RenderedPlan, moraDurationsMS []float64, audioDurationMS float64) (string, error) {
	if rendered == nil {
		return "", fmt.Errorf("synthesis plan is nil")
	}
	if audioDurationMS <= 0 || math.IsNaN(audioDurationMS) || math.IsInf(audioDurationMS, 0) {
		return "", fmt.Errorf("audio duration must be positive and finite")
	}
	morae := rendered.Morae
	if len(morae) == 0 {
		var err error
		morae, err = linguistics.ParseKana(rendered.Reading)
		if err != nil {
			return "", fmt.Errorf("parse reading: %w", err)
		}
	}
	if len(moraDurationsMS) != len(morae) {
		return "", fmt.Errorf("mora durations: got %d values for %d morae", len(moraDurationsMS), len(morae))
	}
	var anchors []anchor
	var cursor float64
	var err error
	if rendered.PhoneAligned() {
		anchors, cursor = phoneAnchors(rendered)
	} else if anchors, cursor, err = moraAnchors(rendered, morae, moraDurationsMS); err != nil {
		return "", err
	}
	if len(anchors) == 0 {
		return "", fmt.Errorf("reading contains no label phones")
	}

	nominalEnd := cursor + rendered.LeadingMarginMS
	if nominalEnd < audioDurationMS-0.01 {
		anchors = append(anchors, anchor{startMS: nominalEnd, phone: "sil"})
	}
	sort.SliceStable(anchors, func(i, j int) bool { return anchors[i].startMS < anchors[j].startMS })
	if anchors[0].startMS > 0.01 {
		anchors = append([]anchor{{startMS: 0, phone: "sil"}}, anchors...)
	} else {
		anchors[0].startMS = 0
	}

	var builder strings.Builder
	for index, current := range anchors {
		start := clamp(current.startMS, 0, audioDurationMS)
		end := audioDurationMS
		if index+1 < len(anchors) {
			end = clamp(anchors[index+1].startMS, start, audioDurationMS)
		}
		if end-start < 0.0001 || current.phone == "" {
			continue
		}
		fmt.Fprintf(&builder, "%d %d %s\n",
			int64(math.Round(start*htkTicksPerMillisecond)),
			int64(math.Round(end*htkTicksPerMillisecond)), current.phone)
	}
	if builder.Len() == 0 {
		return "", fmt.Errorf("label contains no positive-duration phones")
	}
	return builder.String(), nil
}

func phoneAnchors(rendered *render.RenderedPlan) ([]anchor, float64) {
	var anchors []anchor
	end := 0.0
	for _, phone := range rendered.PhoneTimings {
		anchors = append(anchors, anchor{startMS: phone.StartMS + rendered.LeadingMarginMS, phone: phone.Symbol})
		end = math.Max(end, phone.StartMS+phone.DurationMS)
	}
	for position, timing := range rendered.MoraTimings {
		if rendered.Morae[position].Pause {
			anchors = append(anchors, anchor{startMS: timing.StartMS + rendered.LeadingMarginMS, phone: "pau"})
			end = math.Max(end, timing.StartMS+timing.DurationMS)
		}
	}
	return anchors, end
}

func moraAnchors(rendered *render.RenderedPlan, morae []linguistics.Mora, moraDurationsMS []float64) ([]anchor, float64, error) {
	mainUnits := make(map[int]render.RenderedUnit, len(rendered.Units))
	for _, unit := range rendered.Units {
		if unit.Role == "mora" || unit.Role == "" {
			mainUnits[unit.Position] = unit
		}
	}

	anchors := make([]anchor, 0, len(morae)*2+1)
	cursor := 0.0
	for position, mora := range morae {
		duration := math.Max(0, moraDurationsMS[position])
		noteStart := cursor + rendered.LeadingMarginMS
		if mora.Pause {
			anchors = append(anchors, anchor{startMS: noteStart, phone: "pau"})
			cursor += duration
			continue
		}
		unit, ok := mainUnits[position]
		if !ok {
			return nil, 0, fmt.Errorf("mora unit missing at position %d", position)
		}
		if mora.Vowel == "n" || mora.Vowel == "cl" {
			phone := mora.Vowel
			if phone == "n" {
				phone = "N"
			}
			anchors = append(anchors, anchor{startMS: noteStart, phone: phone})
		} else {
			if mora.Consonant != "" {
				preutterance := math.Max(0, unit.EffectivePreutteranceMS)
				anchors = append(anchors, anchor{startMS: math.Max(0, noteStart-preutterance), phone: mora.Consonant})
			}
			anchors = append(anchors, anchor{startMS: noteStart, phone: mora.Vowel})
		}
		cursor += duration
	}
	return anchors, cursor, nil
}

func clamp(value, minimum, maximum float64) float64 {
	return math.Max(minimum, math.Min(maximum, value))
}
