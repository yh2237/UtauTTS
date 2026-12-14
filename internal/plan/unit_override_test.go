package plan

import (
	"math"
	"testing"
)

func TestApplyUnitOverrides(t *testing.T) {
	units := []Unit{{
		OffsetMS: 10, CutoffMS: 20, ConsonantMS: 30, PreutteranceMS: 40, OverlapMS: 5,
		PitchFactor: 1, EnergyFactor: 1,
	}}
	if err := ApplyUnitOverrides(units, []UnitOverride{
		{
			Index:           0,
			OffsetMS:        float64Pointer(12),
			CutoffMS:        float64Pointer(-8),
			ConsonantMS:     float64Pointer(42),
			PreutteranceMS:  float64Pointer(55),
			OverlapMS:       float64Pointer(9),
			PitchFactor:     float64Pointer(1.2),
			EnergyFactor:    float64Pointer(.8),
			ResamplerVolume: intPointer(110),
			Pan:             intPointer(-35),
		},
	}); err != nil {
		t.Fatal(err)
	}
	unit := units[0]
	if original := unit.OriginalTiming(); original.FixedMS != 30 || original.PreutteranceMS != 40 || original.OffsetMS != 10 || original.CutoffMS != 20 || original.OverlapMS != 5 {
		t.Fatalf("original timing = %+v", original)
	}
	if unit.OffsetMS != 12 || unit.CutoffMS != -8 || unit.ConsonantMS != 42 ||
		unit.PreutteranceMS != 55 || unit.OverlapMS != 9 ||
		unit.PitchFactor != 1.2 || unit.EnergyFactor != .8 {
		t.Fatalf("timing override = %+v", unit)
	}
	if unit.ResamplerVolume != 110 || !unit.ResamplerVolumeOverride {
		t.Fatalf("volume override = %+v", unit)
	}
	if unit.Pan != -35 {
		t.Fatalf("pan override = %+v", unit)
	}
}

func TestApplyUnitOverridesRejectsInvalidValues(t *testing.T) {
	if err := ApplyUnitOverrides([]Unit{{}}, []UnitOverride{{Index: 2}}); err == nil {
		t.Fatal("out-of-range unit override was accepted")
	}
	if err := ApplyUnitOverrides([]Unit{{}}, []UnitOverride{{Index: 0, Pan: intPointer(101)}}); err == nil {
		t.Fatal("pan outside -100..100 was accepted")
	}
	if err := ApplyUnitOverrides([]Unit{{}}, []UnitOverride{{
		Index: 0, OffsetMS: float64Pointer(math.Inf(1)),
	}}); err == nil {
		t.Fatal("non-finite offset was accepted")
	}
}

func TestApplyUnitOverridesDoesNotPartiallyApplyInvalidBatch(t *testing.T) {
	units := []Unit{{OffsetMS: 10}, {OffsetMS: 20}}
	err := ApplyUnitOverrides(units, []UnitOverride{
		{Index: 0, OffsetMS: float64Pointer(30)},
		{Index: 2, OffsetMS: float64Pointer(40)},
	})
	if err == nil || units[0].OffsetMS != 10 {
		t.Fatalf("err = %v, first offset = %v", err, units[0].OffsetMS)
	}
}

func float64Pointer(value float64) *float64 { return &value }

func intPointer(value int) *int { return &value }

func TestApplyUnitOverridesByPositionAndRole(t *testing.T) {
	units := []Unit{
		{Position: 0, Role: "mora"},
		{Position: 2, Role: "transition"},
		{Position: 2, Role: "mora"},
		{Position: 2, Role: "ending"},
		{Position: 2, Role: "ending"},
	}
	position := func(v int) *int { return &v }
	err := ApplyUnitOverrides(units, []UnitOverride{
		{Position: position(2), Flags: stringPointer("g-5")},
		{Position: position(2), Role: "transition", Flags: stringPointer("B60")},
		{Position: position(2), Role: "ending", Ordinal: 1, Flags: stringPointer("H10")},
		{Position: position(1), Flags: stringPointer("t5")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if units[2].Flags != "g-5" || units[1].Flags != "B60" || units[4].Flags != "H10" || units[3].Flags != "" || units[0].Flags != "" {
		t.Fatalf("flags = %q %q %q %q %q", units[0].Flags, units[1].Flags, units[2].Flags, units[3].Flags, units[4].Flags)
	}
}

func stringPointer(v string) *string { return &v }
