package flags

import (
	"testing"

	"github.com/yh2237/UtauTTS/internal/worldrender"
)

func TestParseAndMergeFlags(t *testing.T) {
	tokens := Parse("g-5B20Mt+15Mo-10H30ME+25Mr-15b20VO30eb40t+100Mp35MG50MC25WA-30P86e")
	wantKeys := []string{"g", "B", "Mt", "Mo", "H", "ME", "Mr", "b", "VO", "eb", "t", "Mp", "MG", "MC", "W", "A", "P", "e"}
	if len(tokens) != len(wantKeys) {
		t.Fatalf("got %d tokens (%+v), want %d", len(tokens), tokens, len(wantKeys))
	}
	for i, key := range wantKeys {
		if tokens[i].Key != key {
			t.Fatalf("token[%d].Key = %q, want %q", i, tokens[i].Key, key)
		}
	}
	if tokens[0].Value != -5 || tokens[2].Value != 15 || tokens[14].HasValue || tokens[17].HasValue {
		t.Fatalf("unexpected token values: %+v", tokens)
	}

	merged := Merge("g-5Mt+10B60", "g+3Mo-20")
	if merged != "g+3Mt+10B60Mo-20" {
		t.Fatalf("Merge = %q, want %q", merged, "g+3Mt+10B60Mo-20")
	}
	if got := Merge("", "g-5"); got != "g-5" {
		t.Fatalf("Merge empty base = %q", got)
	}
	if got := Merge("g-5", ""); got != "g-5" {
		t.Fatalf("Merge empty override = %q", got)
	}
}

func TestParseWithDescriptorsDisambiguation(t *testing.T) {
	// カスタムYAMLの M1 / M2 が 1文字 M に潰れず分離される。
	customDescs := []Descriptor{
		numFlag("M1", "Custom 1", "m1", "custom", -100, 100, 0, "manifest"),
		numFlag("M2", "Custom 2", "m2", "custom", -100, 100, 0, "manifest"),
	}
	fs := ParseWithDescriptors("M1+15M2-20", customDescs)
	if len(fs.Entries) != 2 || fs.Entries[0].Key != "M1" || fs.Entries[0].Value != 15 || fs.Entries[1].Key != "M2" || fs.Entries[1].Value != -20 {
		t.Fatalf("custom M1/M2 parse = %+v", fs.Entries)
	}
	toggleCustom := ParseWithDescriptors("M1M2", customDescs)
	if len(toggleCustom.Entries) != 2 || toggleCustom.Entries[0].Key != "M1" || toggleCustom.Entries[1].Key != "M2" {
		t.Fatalf("custom toggle M1M2 parse = %+v", toggleCustom.Entries)
	}

	// Moresampler (e + b を持つが eb は持たない) では "eb10" が "e" + "b10" になる。
	moreDescs, ok := BuiltinResamplerProfile("moresampler.exe")
	if !ok {
		t.Fatal("expected moresampler profile")
	}
	moreFS := ParseWithDescriptors("eb10", moreDescs)
	if len(moreFS.Entries) != 2 || moreFS.Entries[0].Key != "e" || moreFS.Entries[0].HasValue || moreFS.Entries[1].Key != "b" || moreFS.Entries[1].Value != 10 {
		t.Fatalf("moresampler eb10 parse = %+v, want [e, b10]", moreFS.Entries)
	}

	// WORLD (eb を持つ) では "eb10" が単一の "eb10" になる。
	worldFS := ParseWithDescriptors("eb10", WorldDescriptors())
	if len(worldFS.Entries) != 1 || worldFS.Entries[0].Key != "eb" || worldFS.Entries[0].Value != 10 {
		t.Fatalf("world eb10 parse = %+v, want [eb10]", worldFS.Entries)
	}

	// エイリアスを持つWORLDで、上書き側の Mt が元レイヤーの Ht を置換する。
	aliasMerged := MergeWithDescriptors(WorldDescriptors(), "g-5Ht+20", "Mt-10")
	if aliasMerged != "g-5Mt-10" {
		t.Fatalf("alias MergeWithDescriptors = %q, want %q", aliasMerged, "g-5Mt-10")
	}
}

func TestParseWorldFlags(t *testing.T) {
	if !ParseWorld("").IsNeutral() {
		t.Fatal("empty flags should be neutral")
	}
	if !ParseWorld("B50g0Mt0Mo0H0C0ME0Mr0b0VO100eb0t0Mp0MG0MC0W0A0P0").IsNeutral() {
		t.Fatal("explicit neutral values should be neutral")
	}
	if !ParseWorld("eY0Md+20").IsNeutral() {
		t.Fatal("unknown flags should leave FrameFlags neutral")
	}
	wf := ParseWorld("g-12B80Mt+30Mo-25H40C60ME+45Mr-20b30VO20eb50t-150Mp40MG60MC35WA-40P86")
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
	alias := ParseWorld("Ht+25Ho-15Hv40gw250")
	if alias[worldrender.FlagTension] != 25 || alias[worldrender.FlagMouth] != -15 ||
		alias[worldrender.FlagVoicingReduction] != 60 || alias[worldrender.FlagGrowl] != 50 {
		t.Fatalf("alias ParseWorld = %+v", alias)
	}
	combined := ParseWorld("B80Mb+50g-200H120t2000")
	if combined[worldrender.FlagBreathiness] != 100 || combined[worldrender.FlagGender] != -100 ||
		combined[worldrender.FlagLowpass] != 99 || combined[worldrender.FlagPitchShiftCents] != 1200 {
		t.Fatalf("clamped ParseWorld = %+v", combined)
	}
	override := ParseWorld("g-10g+8")
	if override[worldrender.FlagGender] != 8 {
		t.Fatalf("last-wins Gender = %v, want 8", override[worldrender.FlagGender])
	}
}

func TestValidateRejectsWhitespaceAndControl(t *testing.T) {
	if err := Validate("g-5Mt+10"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, bad := range []string{"g-5 Mt+10", "g-5\tB20", `g5"&echo X&"`, "g5|x", "g5%PATH%", "ｇ5"} {
		if err := Validate(bad); err == nil {
			t.Fatalf("expected error for %q", bad)
		}
	}
}

func TestNormalizeRemovesWhitespace(t *testing.T) {
	got, err := Normalize(" g-5 B60\tMt+15\n")
	if err != nil || got != "g-5B60Mt+15" {
		t.Fatalf("Normalize = %q, %v", got, err)
	}
	if _, err := Normalize("g5&B60"); err == nil {
		t.Fatal("expected error for '&'")
	}
}
