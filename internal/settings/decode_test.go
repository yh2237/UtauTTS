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

func TestTableRestrictsRendererAndMethod(t *testing.T) {
	for _, id := range []string{"stretch_adapt", "stretch_adapt_strength"} {
		setting, ok := Lookup(id)
		if !ok {
			t.Fatalf("missing setting %q", id)
		}
		if setting.AppliesToRenderer(" CLASSIC ") || !setting.AppliesToRenderer(" WORLD ") {
			t.Fatalf("%s renderers = %v", id, setting.Renderers)
		}
	}
	for _, id := range []string{"pause_duration_ms", "leading_preutterance_ms"} {
		setting, ok := Lookup(id)
		if !ok {
			t.Fatalf("missing setting %q", id)
		}
		if !setting.AppliesToMethod("waveform-synthesis") || setting.AppliesToMethod("reference-matching") {
			t.Fatalf("%s methods = %v", id, setting.Methods)
		}
	}
}
