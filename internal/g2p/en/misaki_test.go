package en

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"testing"
)

func TestMisakiGoldMatchesPinnedRevision(t *testing.T) {
	reader, err := gzip.NewReader(bytes.NewReader(misakiGoldDictionary))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.New()
	if _, err := io.Copy(sum, reader); err != nil {
		t.Fatal(err)
	}
	if got := hex.EncodeToString(sum.Sum(nil)); got != "dc414872a49a28ae6c141463d502fd945f3b2fde040484fdc47d00cc4612686f" {
		t.Errorf("us_gold.json sha256 = %s", got)
	}
}
