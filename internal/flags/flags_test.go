package flags

import "testing"

func TestParseAndMergeFlags(t *testing.T) {
	tokens := Parse("g-5Mt+15We")
	if len(tokens) != 4 ||
		tokens[0].Key != "g" || tokens[0].Value != -5 ||
		tokens[1].Key != "Mt" || tokens[1].Value != 15 ||
		tokens[2].Key != "W" || tokens[2].HasValue ||
		tokens[3].Key != "e" || tokens[3].HasValue {
		t.Fatalf("unexpected token values: %+v", tokens)
	}

	merged := Merge("g-5Mt+10B60", "g+3Mo-20")
	if merged != "g+3Mt+10B60Mo-20" {
		t.Fatalf("Merge = %q, want %q", merged, "g+3Mt+10B60Mo-20")
	}
}

func TestParseWithDescriptorsDisambiguation(t *testing.T) {
	// カスタムYAMLの M1 / M2 が 1文字 M に潰れず分離される。
	customDescs := []Descriptor{
		Numerical("M1", "Custom 1", "m1", "custom", -100, 100, 0, "manifest"),
		Numerical("M2", "Custom 2", "m2", "custom", -100, 100, 0, "manifest"),
	}
	fs := ParseWithDescriptors("M1+15M2-20", customDescs)
	if len(fs.Entries) != 2 || fs.Entries[0].Key != "M1" || fs.Entries[0].Value != 15 || fs.Entries[1].Key != "M2" || fs.Entries[1].Value != -20 {
		t.Fatalf("custom M1/M2 parse = %+v", fs.Entries)
	}
	toggleCustom := ParseWithDescriptors("M1M2", customDescs)
	if len(toggleCustom.Entries) != 2 || toggleCustom.Entries[0].Key != "M1" || toggleCustom.Entries[1].Key != "M2" {
		t.Fatalf("custom toggle M1M2 parse = %+v", toggleCustom.Entries)
	}

}

func TestValidateAllowsOnlyFlagSyntax(t *testing.T) {
	if err := Validate("g-5Mt+10e.5"); err != nil {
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

func TestMergeUnitKeepsPhraseFlagsFromUtterance(t *testing.T) {
	descriptors := []Descriptor{
		Numerical("g", "Gender", "gen", "timbre", -100, 100, 0, "test"),
		Numerical("P", "Peak", "p", "dynamics", 0, 100, 86, "test").Phrase(),
	}
	if got := MergeUnit(descriptors, "g-5P80", "g+10P20"); got != "g+10P80" {
		t.Fatalf("MergeUnit = %q, want g+10P80", got)
	}
}

func TestOptionsFlagsShareOneGroup(t *testing.T) {
	stretch := Descriptor{Flag: "e", Name: "Stretch", Type: "options", Options: []string{"", "e", "E"}}
	if got := MergeWithDescriptors([]Descriptor{stretch}, "eg5", "E"); got != "Eg5" {
		t.Fatalf("merge = %q, want Eg5", got)
	}
}

func TestParseSaturatesOverflowingValues(t *testing.T) {
	entries := Parse("W99999999999999999999g-99999999999")
	if len(entries) != 2 || !entries[0].HasValue || entries[0].Value != 2147483647 ||
		!entries[1].HasValue || entries[1].Value != -2147483648 {
		t.Fatalf("Parse = %+v", entries)
	}
	if entries[0].String() != "W99999999999999999999" {
		t.Fatalf("raw value changed: %q", entries[0].String())
	}
}
