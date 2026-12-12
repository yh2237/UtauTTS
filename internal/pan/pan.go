// Package panは、原音ごとのパンを左右の音量にする。
package pan

import "math"

// Gainsは、-100（左）から100（右）のパンを左右の倍率にする。
// 中央は左右とも1倍にし、寄せた側も1倍のまま反対側だけを下げる。
// モノラルの出力と中央の音量をそろえ、寄せた側が割れないようにするため。
func Gains(value float64) (left, right float64) {
	value = math.Max(-1, math.Min(1, value/100))
	// cos(|v|π/2)をsinで書き、端で0、中央で1ちょうどにする。
	far := math.Sin((1 - math.Abs(value)) * math.Pi / 2)
	if value > 0 {
		return far, 1
	}
	return 1, far
}
