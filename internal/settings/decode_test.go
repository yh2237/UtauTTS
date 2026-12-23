package settings

import (
	"encoding/json"
	"testing"
)

func TestDecodeChecksTypeAndRange(t *testing.T) {
	mora, _ := Lookup("mora_duration_ms")
	if value, err := mora.Decode(json.RawMessage(`130`)); err != nil || value != 130.0 {
		t.Fatalf("mora 130 = %v, %v", value, err)
	}
	for _, raw := range []string{`true`, `"130"`, `130.5`, `10`, `100000`} {
		if _, err := mora.Decode(json.RawMessage(raw)); err == nil {
			t.Errorf("mora_duration_ms accepted %s", raw)
		}
	}
	warp, _ := Lookup("timing_warp")
	if value, err := warp.Decode(json.RawMessage(`false`)); err != nil || value != false {
		t.Fatalf("timing_warp false = %v, %v", value, err)
	}
	if _, err := warp.Decode(json.RawMessage(`"false"`)); err == nil {
		t.Error("timing_warp accepted a string")
	}
	choice := Setting{ID: "choice", Type: "enum", Options: []Option{{Value: "a"}}}
	if _, err := choice.Decode(json.RawMessage(`"b"`)); err == nil {
		t.Error("enum accepted an unknown option")
	}
}

func TestSettingApplicability(t *testing.T) {
	microprosody, _ := Lookup("microprosody")
	if !microprosody.AppliesTo("waveform-synthesis", "", "ja") ||
		microprosody.AppliesTo("reference-matching", "world", "ja") ||
		microprosody.AppliesTo("waveform-synthesis", "classic", "ja") ||
		microprosody.AppliesTo("waveform-synthesis", "world", "en") {
		t.Fatal("microprosody applicability is wrong")
	}
	timingWarp, _ := Lookup("timing_warp")
	if !timingWarp.AppliesTo("waveform-synthesis", "world", "ja") || timingWarp.AppliesTo("waveform-synthesis", "classic", "ja") ||
		timingWarp.AppliesTo("waveform-synthesis", "world", "en") {
		t.Fatal("timing_warp applicability is wrong")
	}
	boundaryTone, _ := Lookup("boundary_tone")
	if boundaryTone.AppliesTo("reference-matching", "world", "ja") || !boundaryTone.AppliesTo("waveform-synthesis", "", "ja") {
		t.Fatal("boundary_tone applicability is wrong")
	}
}
