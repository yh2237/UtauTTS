package refspeech

import (
	"fmt"

	idxservice "github.com/yh2237/UtauIDX/service"
)

type CleanupResult idxservice.CleanupResult

func (r CleanupResult) Summary() string {
	if r.Indexes == 0 && r.Parts == 0 {
		return ""
	}
	return fmt.Sprintf("索引のキャッシュを整理しました（使えない索引 %d 件、未使用の部分キャッシュ %d 件、%.1f MB）",
		r.Indexes, r.Parts, float64(r.Bytes)/(1<<20))
}

func Cleanup(dir string) (CleanupResult, error) {
	result, err := idxservice.Cleanup(dir)
	return CleanupResult(result), err
}
