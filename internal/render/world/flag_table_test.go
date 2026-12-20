package world

import (
	"math"
	"testing"

	"github.com/yh2237/UtauTTS/internal/worldrender"
)

func TestParseWorldFlags(t *testing.T) {
	if !parseWorldFlags("").IsNeutral() {
		t.Fatal("empty flags should be neutral")
	}
	if !parseWorldFlags("B50Mb0g0Mt0H0h0Y100Mv100t0W0P0").IsNeutral() {
		t.Fatal("explicit neutral values should be neutral")
	}
	if !parseWorldFlags("Mo-25VO20eb50MG60").IsNeutral() {
		t.Fatal("unknown flags should leave FrameFlags neutral")
	}
	wf := parseWorldFlags("g-12B80Mt+30H40h20Y70Mv20t-150WP86")
	if wf[worldrender.FlagGender] != -12 || wf[worldrender.FlagBreathiness] != 60 ||
		wf[worldrender.FlagTension] != 30 || wf[worldrender.FlagLowpass] != 40 ||
		wf[worldrender.FlagHighpass] != 20 || wf[worldrender.FlagVowelBreathReduction] != 30 ||
		wf[worldrender.FlagVoicingReduction] != 80 || wf[worldrender.FlagPitchShiftCents] != -150 ||
		wf[worldrender.FlagRobot] != 100 || wf[worldrender.FlagPeakCompressor] != 86 {
		t.Fatalf("ParseWorld = %+v", wf)
	}
	clamped := parseWorldFlags("B80Mb+50g-200H120t2000")
	if clamped[worldrender.FlagBreathiness] != 100 || clamped[worldrender.FlagGender] != -100 ||
		clamped[worldrender.FlagLowpass] != 99 || clamped[worldrender.FlagPitchShiftCents] != 1200 {
		t.Fatalf("clamped ParseWorld = %+v", clamped)
	}
	if got := parseWorldFlags("g-10g+8")[worldrender.FlagGender]; got != 8 {
		t.Fatalf("last-wins Gender = %v, want 8", got)
	}
}

func TestParseWorldFlagsOverflowAndNaN(t *testing.T) {
	if got := parseWorldFlags("g99999999999999999999")[worldrender.FlagGender]; got != 100 {
		t.Fatalf("overflowing g = %v, want clamped 100", got)
	}
	if got := parseWorldFlags("g-99999999999999999999")[worldrender.FlagGender]; got != -100 {
		t.Fatalf("underflowing g = %v, want -100", got)
	}
	if got := clamp(math.NaN(), -100, 100); got != 0 {
		t.Fatalf("clamp(NaN) = %v, want 0", got)
	}
	if got := clamp(math.NaN(), 10, 100); got != 10 {
		t.Fatalf("clamp(NaN, 10, 100) = %v, want 10", got)
	}
}
