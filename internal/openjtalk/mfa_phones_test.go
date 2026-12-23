package openjtalk

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func TestCapturedMFAMoraPhones(t *testing.T) {
	data, err := os.ReadFile("testdata/mfa_mora_phones.json")
	if err != nil {
		t.Fatal(err)
	}
	var expected map[string][]string
	if err := json.Unmarshal(data, &expected); err != nil {
		t.Fatal(err)
	}
	for mora, want := range expected {
		if got := MoraPhones(mora); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %v, want %v", mora, got, want)
		}
	}
}
