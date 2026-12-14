package world

import (
	"math"

	"github.com/yh2237/UtauTTS/internal/worldrender"
)

const singleCVLegatoSkipMS = 40.0

// 立ち上がりを飛ばし、母音の安定部から鳴らす。
func singleCVLegatoAnchors(sourceOnset, targetOnset, requiredLength, sourceDuration float64) []worldrender.SpeechAnchor {
	start := sourceOnset + singleCVLegatoSkipMS
	head := start + targetOnset*0.5
	end := sourceDuration - 15 // 解析はフレーム単位に丸め、oto.offsetの端数だけ後ろへずれる
	if targetOnset <= 0 || requiredLength <= targetOnset+10 || head+20 >= end || math.IsNaN(start+head+end) {
		return nil
	}
	return []worldrender.SpeechAnchor{
		{TargetMS: 0, SourceMS: start},
		{TargetMS: targetOnset, SourceMS: head},
		{TargetMS: requiredLength, SourceMS: end},
	}
}
