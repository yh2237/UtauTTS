package world

import (
	"math"
	"testing"

	"github.com/yh2237/UtauTTS/internal/render/flags"
	"github.com/yh2237/UtauTTS/internal/worldrender"
)

func TestWorldDescriptorsParseAndMerge(t *testing.T) {
	// WORLD (eb を持つ) では "eb10" が単一の "eb10" になる。
	worldFS := flags.ParseWithDescriptors("eb10", Descriptors())
	if len(worldFS.Entries) != 1 || worldFS.Entries[0].Key != "eb" || worldFS.Entries[0].Value != 10 {
		t.Fatalf("world eb10 parse = %+v, want [eb10]", worldFS.Entries)
	}

	// エイリアスを持つWORLDで、上書き側の Mt が元レイヤーの Ht を置換する。
	aliasMerged := flags.MergeWithDescriptors(Descriptors(), "g-5Ht+20", "Mt-10")
	if aliasMerged != "g-5Mt-10" {
		t.Fatalf("alias MergeWithDescriptors = %q, want %q", aliasMerged, "g-5Mt-10")
	}
}

func TestParseWorldFlags(t *testing.T) {
	if !parseWorldFlags("").IsNeutral() {
		t.Fatal("empty flags should be neutral")
	}
	if !parseWorldFlags("B50g0Mt0Mo0H0C0ME0Mr0b0VO100eb0t0Mp0MG0MC0W0A0P0").IsNeutral() {
		t.Fatal("explicit neutral values should be neutral")
	}
	if !parseWorldFlags("eY0Md+20").IsNeutral() {
		t.Fatal("unknown flags should leave FrameFlags neutral")
	}
	wf := parseWorldFlags("g-12B80Mt+30Mo-25H40C60ME+45Mr-20b30VO20eb50t-150Mp40MG60MC35WA-40P86")
	if wf[worldrender.FlagGender] != -12 || wf[worldrender.FlagBreathiness] != 60 ||
		wf[worldrender.FlagTension] != 30 || wf[worldrender.FlagMouth] != -25 ||
		wf[worldrender.FlagLowpass] != 40 || wf[worldrender.FlagSoftness] != 60 ||
		wf[worldrender.FlagFormantEmphasis] != 45 || wf[worldrender.FlagResonance] != -20 ||
		wf[worldrender.FlagConsonantGain] != 30 || wf[worldrender.FlagVoicingReduction] != 80 ||
		wf[worldrender.FlagEndBreathiness] != 50 || wf[worldrender.FlagPitchShiftCents] != -150 ||
		wf[worldrender.FlagPitchJitter] != 40 || wf[worldrender.FlagGrowl] != 60 ||
		wf[worldrender.FlagCoarseness] != 35 || wf[worldrender.FlagRobot] != 100 ||
		wf[worldrender.FlagPitchAmplitude] != -40 || wf[worldrender.FlagPeakCompressor] != 86 {
		t.Fatalf("ParseWorld = %+v", wf)
	}
	alias := parseWorldFlags("Ht+25Ho-15Hv40gw250")
	if alias[worldrender.FlagTension] != 25 || alias[worldrender.FlagMouth] != -15 ||
		alias[worldrender.FlagVoicingReduction] != 60 || alias[worldrender.FlagGrowl] != 50 {
		t.Fatalf("alias ParseWorld = %+v", alias)
	}
	combined := parseWorldFlags("B80Mb+50g-200H120t2000")
	if combined[worldrender.FlagBreathiness] != 100 || combined[worldrender.FlagGender] != -100 ||
		combined[worldrender.FlagLowpass] != 99 || combined[worldrender.FlagPitchShiftCents] != 1200 {
		t.Fatalf("clamped ParseWorld = %+v", combined)
	}
	override := parseWorldFlags("g-10g+8")
	if override[worldrender.FlagGender] != 8 {
		t.Fatalf("last-wins Gender = %v, want 8", override[worldrender.FlagGender])
	}
}

func TestParseWorldFlagsOverflowAndNaN(t *testing.T) {
	if got := parseWorldFlags("W99999999999999999999")[worldrender.FlagRobot]; got != 100 {
		t.Fatalf("overflowing W = %v, want clamped 100", got)
	}
	if got := parseWorldFlags("W-99999999999999999999")[worldrender.FlagRobot]; got != 0 {
		t.Fatalf("underflowing W = %v, want 0", got)
	}
	if got := clamp(math.NaN(), -100, 100); got != 0 {
		t.Fatalf("clamp(NaN) = %v, want 0", got)
	}
	if got := clamp(math.NaN(), 10, 100); got != 10 {
		t.Fatalf("clamp(NaN, 10, 100) = %v, want 10", got)
	}
}
