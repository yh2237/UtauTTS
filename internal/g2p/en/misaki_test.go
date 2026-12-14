package en

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestMisakiDictionariesMatchPinnedRevision(t *testing.T) {
	gold, silver, err := MisakiDictionaries()
	if err != nil {
		t.Fatal(err)
	}
	for name, test := range map[string]struct {
		data []byte
		want string
	}{
		"us_gold.json":   {gold, "dc414872a49a28ae6c141463d502fd945f3b2fde040484fdc47d00cc4612686f"},
		"us_silver.json": {silver, "de8f67be911bb6c659187b4a65fd966b6a30e56350e0f790d763210b053ac475"},
	} {
		sum := sha256.Sum256(test.data)
		if got := hex.EncodeToString(sum[:]); got != test.want {
			t.Errorf("%s sha256 = %s, want %s", name, got, test.want)
		}
	}
}
