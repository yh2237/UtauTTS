package world

import (
	"strings"
	"testing"

	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/render/base"
)

func TestWorldRejectsUnknownCVVCTimingBeforeResolvingAssets(t *testing.T) {
	_, err := base.RenderPlan(Renderer{}, &plan.Plan{CVVCTiming: "unknown", Units: []plan.Unit{{Role: "mora"}}}, base.Config{})
	if err == nil || !strings.Contains(err.Error(), "unknown CVVC timing mode") {
		t.Fatalf("unexpected error: %v", err)
	}
}
