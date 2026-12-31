package plan

import (
	"fmt"
	"math"

	"github.com/yh2237/UtauTTS/internal/flags"
)

// 発話内の原音1つだけに適用する。otoや録音は変更しない。
// Positionがあれば、モーラの番号と役割（Role）で原音を指す。なければIndexを合成計画の原音の番号として読む（旧形式）。
type UnitOverride struct {
	Index    int    `json:"unit_index"`
	Position *int   `json:"position,omitempty"`
	Role     string `json:"role,omitempty"`
	// Ordinalは同じモーラ・役割の原音の何番目か。語末の原音（ending）が複数あるときに使う。
	Ordinal         int      `json:"ordinal,omitempty"`
	OffsetMS        *float64 `json:"offset_ms,omitempty"`
	CutoffMS        *float64 `json:"cutoff_ms,omitempty"`
	ConsonantMS     *float64 `json:"consonant_ms,omitempty"`
	PreutteranceMS  *float64 `json:"preutterance_ms,omitempty"`
	OverlapMS       *float64 `json:"overlap_ms,omitempty"`
	PitchFactor     *float64 `json:"pitch_factor,omitempty"`
	EnergyFactor    *float64 `json:"energy_factor,omitempty"`
	ResamplerVolume *int     `json:"resampler_volume,omitempty"`
	Pan             *int     `json:"pan,omitempty"`
	Flags           *string  `json:"flags,omitempty"`
}

func (o UnitOverride) TargetRole() string {
	if o.Role == "" {
		return "mora"
	}
	return o.Role
}

// CVVCの遷移などは原音の選び方で増減するので、指した原音がなければfalseを返して上書きを使わない。
func (o UnitOverride) unitIndex(units []Unit) (int, bool, error) {
	if o.Position == nil {
		if o.Index < 0 || o.Index >= len(units) {
			return 0, false, fmt.Errorf("unit override index %d is out of range", o.Index)
		}
		return o.Index, true, nil
	}
	if *o.Position < 0 || o.Ordinal < 0 {
		return 0, false, fmt.Errorf("unit override position %d/%d is out of range", *o.Position, o.Ordinal)
	}
	role, ordinal := o.TargetRole(), 0
	for index, unit := range units {
		if unit.Position != *o.Position || unit.Role != role {
			continue
		}
		if ordinal == o.Ordinal {
			return index, true, nil
		}
		ordinal++
	}
	return 0, false, nil
}

func ApplyUnitOverrides(units []Unit, overrides []UnitOverride) error {
	targets := make([]int, len(overrides))
	seen := make(map[int]struct{}, len(overrides))
	for i, override := range overrides {
		index, ok, err := override.unitIndex(units)
		if err != nil {
			return err
		}
		targets[i] = -1
		if !ok {
			continue
		}
		if _, exists := seen[index]; exists {
			return fmt.Errorf("duplicate unit override for unit %d", index)
		}
		seen[index] = struct{}{}
		if err := validateUnitOverride(override); err != nil {
			return fmt.Errorf("unit override %d: %w", index, err)
		}
		targets[i] = index
	}

	for i, override := range overrides {
		if targets[i] < 0 || units[targets[i]].Role != "mora" {
			continue
		}
		for j := range units {
			if units[j].Position == units[targets[i]].Position {
				override.applyExpression(&units[j])
			}
		}
	}

	for i, override := range overrides {
		if targets[i] < 0 {
			continue
		}
		unit := &units[targets[i]]
		if override.OffsetMS != nil || override.CutoffMS != nil || override.ConsonantMS != nil || override.PreutteranceMS != nil || override.OverlapMS != nil {
			unit.preserveTiming()
			unit.SpeechSourceAnchorsMS, unit.SpeechTargetAnchorsMS = nil, nil
		}
		if override.OffsetMS != nil {
			unit.OffsetMS = *override.OffsetMS
		}
		if override.CutoffMS != nil {
			unit.CutoffMS = *override.CutoffMS
		}
		if override.ConsonantMS != nil {
			unit.ConsonantMS = *override.ConsonantMS
		}
		if override.PreutteranceMS != nil {
			unit.PlacementOverride = true
			unit.PreutteranceMS = *override.PreutteranceMS
		}
		if override.OverlapMS != nil {
			unit.PlacementOverride = true
			unit.OverlapMS = *override.OverlapMS
			unit.Join = nil
		}
		if override.PitchFactor != nil {
			unit.PitchFactor = *override.PitchFactor
		}
		override.applyExpression(unit)
	}
	return nil
}

func (o UnitOverride) applyExpression(unit *Unit) {
	if o.EnergyFactor != nil {
		unit.EnergyFactor = *o.EnergyFactor
	}
	if o.ResamplerVolume != nil {
		unit.ResamplerVolume = *o.ResamplerVolume
		unit.ResamplerVolumeOverride = true
	}
	if o.Pan != nil {
		unit.Pan = *o.Pan
	}
	if o.Flags != nil {
		unit.Flags, _ = flags.Normalize(*o.Flags)
	}
}

const (
	maxOverrideTimingMS    = 600000
	maxOverridePlacementMS = 10000
)

func validateUnitOverride(override UnitOverride) error {
	switch override.TargetRole() {
	case "mora", "transition", "ending":
	default:
		return fmt.Errorf("unknown role %q", override.Role)
	}
	if override.Ordinal < 0 {
		return fmt.Errorf("ordinal must be non-negative")
	}
	for name, value := range map[string]*float64{
		"offset_ms": override.OffsetMS,
		"cutoff_ms": override.CutoffMS,
	} {
		if value != nil && (!finite(*value) || math.Abs(*value) > maxOverrideTimingMS) {
			return fmt.Errorf("%s must be finite and within +/-%d", name, maxOverrideTimingMS)
		}
	}
	for name, value := range map[string]*float64{
		"consonant_ms":    override.ConsonantMS,
		"preutterance_ms": override.PreutteranceMS,
		"overlap_ms":      override.OverlapMS,
	} {
		if value != nil && (!finite(*value) || *value < 0 || *value > maxOverridePlacementMS) {
			return fmt.Errorf("%s must be between 0 and %d", name, maxOverridePlacementMS)
		}
	}
	for name, value := range map[string]*float64{
		"pitch_factor":  override.PitchFactor,
		"energy_factor": override.EnergyFactor,
	} {
		if value != nil && (!finite(*value) || *value <= 0) {
			return fmt.Errorf("%s must be finite and positive", name)
		}
	}
	if override.ResamplerVolume != nil && (*override.ResamplerVolume < 0 || *override.ResamplerVolume > 200) {
		return fmt.Errorf("resampler_volume must be between 0 and 200")
	}
	if override.Pan != nil && (*override.Pan < -100 || *override.Pan > 100) {
		return fmt.Errorf("pan must be between -100 and 100")
	}
	if override.Flags != nil {
		if _, err := flags.Normalize(*override.Flags); err != nil {
			return err
		}
	}
	return nil
}

func finite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

// ValidateUnitOverridesは、原音単位の編集値が使える範囲かを、合成計画を作る前に確かめる。
func ValidateUnitOverrides(overrides []UnitOverride) error {
	for index, override := range overrides {
		if err := validateUnitOverride(override); err != nil {
			return fmt.Errorf("unit override %d: %w", index, err)
		}
	}
	return nil
}
