package midi

import "testing"

func TestParse(t *testing.T) {
	cases := []struct {
		tone string
		want int
		err  bool
	}{
		{"C4", 60, false},
		{"B3", 59, false},
		{"F#5", 78, false},
		{"Bb3", 58, false},
		{"60", 60, false},
		{"", 0, true},
		{"H4", 0, true},
		{"C10", 0, true},
	}
	for _, tc := range cases {
		got, err := Parse(tc.tone)
		if tc.err {
			if err == nil {
				t.Errorf("Parse(%q) expected error, got %d", tc.tone, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("Parse(%q) unexpected error: %v", tc.tone, err)
			continue
		}
		if got != tc.want {
			t.Errorf("Parse(%q) = %d, want %d", tc.tone, got, tc.want)
		}
	}
}
