package pitch

import (
	"math"
	"math/bits"
	"slices"
	"sync"
)

// Detectorは作業配列を再利用する。ゼロ値で使えるが、同じ値を並行して呼ばない。
type Detector struct {
	difference []float64
	values     []float64
	centered   []float64
	prefix     []float64
	re         []float64
	im         []float64
	power      []float64
}

func EstimateMedian(wave []float64, sampleRate int) float64 {
	var detector Detector
	return detector.EstimateMedian(wave, sampleRate)
}

func (d *Detector) EstimateMedian(wave []float64, sampleRate int) float64 {
	if sampleRate <= 0 {
		return 0
	}
	window := frames(40, sampleRate)
	hop := max(1, frames(10, sampleRate))
	if window < 1 {
		return 0
	}
	if len(wave) < window {
		return d.Estimate(wave, sampleRate)
	}
	count := (len(wave)-window)/hop + 1
	if cap(d.values) < count {
		d.values = make([]float64, 0, count)
	}
	values := d.values[:0]
	for start := 0; start+window <= len(wave); start += hop {
		if value := d.Estimate(wave[start:start+window], sampleRate); value > 0 {
			values = append(values, value)
		}
	}
	d.values = values
	if len(values) == 0 {
		return 0
	}
	slices.Sort(values)
	middle := len(values) / 2
	if len(values)%2 == 1 {
		return values[middle]
	}
	return (values[middle-1] + values[middle]) / 2
}

func Estimate(frame []float64, sampleRate int) float64 {
	var detector Detector
	return detector.Estimate(frame, sampleRate)
}

func (d *Detector) Estimate(frame []float64, sampleRate int) float64 {
	n := len(frame)
	if sampleRate <= 0 || n < 16 {
		return 0
	}
	sum, sumSq := 0.0, 0.0
	for _, value := range frame {
		sum += value
		sumSq += value * value
	}
	if math.Sqrt(sumSq/float64(n)) < 0.003 {
		return 0
	}
	mean := sum / float64(n)
	if cap(d.centered) < n {
		d.centered = make([]float64, n)
	}
	centered := d.centered[:n]
	if cap(d.prefix) < n+1 {
		d.prefix = make([]float64, n+1)
	}
	prefix := d.prefix[:n+1]
	prefix[0] = 0
	energy := 0.0
	for i, value := range frame {
		delta := value - mean
		centered[i] = delta
		energy += delta * delta
		prefix[i+1] = energy
	}
	if math.Sqrt(energy/float64(n)) < 0.003 {
		return 0
	}
	minLag, maxLag := max(2, sampleRate/500), min(n/2, sampleRate/60)
	if minLag >= maxLag {
		return 0
	}
	if cap(d.difference) < maxLag+1 {
		d.difference = make([]float64, maxLag+1)
	}
	difference := d.difference[:maxLag+1]
	if maxLag <= 32 {
		for lag := 1; lag <= maxLag; lag++ {
			diff := 0.0
			left, right := centered[:n-lag], centered[lag:]
			for i, value := range left {
				delta := value - right[i]
				diff += delta * delta
			}
			difference[lag] = diff
		}
	} else {
		d.differenceFFT(centered, prefix, maxLag, difference)
	}
	cumulative := 0.0
	for lag := 1; lag <= maxLag; lag++ {
		cumulative += difference[lag]
		if lag >= minLag && cumulative > 0 {
			difference[lag] = difference[lag] * float64(lag) / cumulative
		}
	}
	bestValue, bestLag := math.Inf(1), 0
	for lag := minLag; lag <= maxLag; lag++ {
		if difference[lag] < bestValue {
			bestValue, bestLag = difference[lag], lag
		}
		if difference[lag] < 0.15 && (lag == maxLag || difference[lag+1] >= difference[lag]) {
			bestLag, bestValue = lag, difference[lag]
			break
		}
	}
	if bestLag == 0 {
		return 0
	}
	bestLag, bestValue = fundamentalLag(difference, bestLag, bestValue, minLag)
	if bestValue > 0.35 {
		return 0
	}
	refined := float64(bestLag)
	if bestLag > minLag && bestLag < maxLag {
		left, center, right := difference[bestLag-1], difference[bestLag], difference[bestLag+1]
		denominator := left - 2*center + right
		if math.Abs(denominator) > 1e-12 {
			refined += 0.5 * (left - right) / denominator
		}
	}
	return float64(sampleRate) / refined
}

// differenceFFT computes the exact YIN difference function via real-packed half-size FFT.
// d(tau) = sum_{i=0}^{n-tau-1} (x[i] - x[i+tau])^2
//
//	= prefix[n-tau] + (prefix[n] - prefix[tau]) - 2 * autocorr[tau].
func (d *Detector) differenceFFT(x, prefix []float64, maxLag int, difference []float64) {
	n := len(x)
	m := 1
	for m < n+maxLag {
		m <<= 1
	}
	k := m >> 1
	plan := getFFTPlan(k)

	if cap(d.re) < k {
		d.re = make([]float64, k)
		d.im = make([]float64, k)
	}
	re, im := d.re[:k], d.im[:k]
	pairs := n >> 1
	for i := range pairs {
		re[i] = x[2*i]
		im[i] = x[2*i+1]
	}
	idx := pairs
	if n&1 == 1 {
		re[idx] = x[n-1]
		im[idx] = 0
		idx++
	}
	clear(re[idx:k])
	clear(im[idx:k])

	fftRadix2(re, im, plan, false)

	if cap(d.power) < k+1 {
		d.power = make([]float64, k+1)
	}
	power := d.power[:k+1]
	r0, i0 := re[0], im[0]
	x0 := r0 + i0
	xk := r0 - i0
	power[0] = x0 * x0
	power[k] = xk * xk

	cosHalf, sinHalf := plan.halfCos, plan.halfSin
	halfK := k >> 1
	for j := 1; j < halfK; j++ {
		mj := k - j
		z1r, z1i := re[j], im[j]
		z2r, z2i := re[mj], im[mj]
		ar := 0.5 * (z1r + z2r)
		ai := 0.5 * (z1i - z2i)
		br := 0.5 * (z1i + z2i)
		bi := 0.5 * (z2r - z1r)
		c, s := cosHalf[j], sinHalf[j]
		wbr := br*c + bi*s
		wbi := bi*c - br*s
		xr1, xi1 := ar+wbr, ai+wbi
		xr2, xi2 := ar-wbr, ai-wbi
		power[j] = xr1*xr1 + xi1*xi1
		power[mj] = xr2*xr2 + xi2*xi2
	}
	if halfK > 0 {
		zr, zi := re[halfK], im[halfK]
		power[halfK] = zr*zr + zi*zi
	}

	re[0] = 0.5 * (power[0] + power[k])
	im[0] = 0.5 * (power[0] - power[k])
	for j := 1; j < halfK; j++ {
		mj := k - j
		pk, pm := power[j], power[mj]
		even := 0.5 * (pk + pm)
		odd := 0.5 * (pk - pm)
		c, s := cosHalf[j], sinHalf[j]
		re[j] = even - s*odd
		im[j] = c * odd
		re[mj] = even + s*odd
		im[mj] = c * odd
	}
	if halfK > 0 {
		re[halfK] = power[halfK]
		im[halfK] = 0
	}

	fftRadix2(re, im, plan, true)

	invK := 1.0 / float64(k)
	total := prefix[n]
	for lag := 1; lag <= maxLag; lag++ {
		var corr float64
		if lag&1 == 0 {
			corr = re[lag>>1] * invK
		} else {
			corr = im[lag>>1] * invK
		}
		val := prefix[n-lag] + (total - prefix[lag]) - 2*corr
		if val < 0 {
			val = 0
		}
		difference[lag] = val
	}
}

type fftPlan struct {
	n       int
	bitrev  []int
	twCos   []float64
	twSin   []float64
	halfCos []float64
	halfSin []float64
}

var fftPlans sync.Map

func getFFTPlan(n int) *fftPlan {
	if cached, ok := fftPlans.Load(n); ok {
		return cached.(*fftPlan)
	}
	shift := bits.TrailingZeros(uint(n))
	bitrev := make([]int, n)
	for i := range n {
		bitrev[i] = int(bits.Reverse(uint(i)) >> (bits.UintSize - shift))
	}
	twCos := make([]float64, n)
	twSin := make([]float64, n)
	for step := 2; step <= n; step <<= 1 {
		half := step >> 1
		angle := -2 * math.Pi / float64(step)
		for j := range half {
			s, c := math.Sincos(angle * float64(j))
			twCos[half+j] = c
			twSin[half+j] = s
		}
	}
	halfK := n >> 1
	halfCos := make([]float64, halfK+1)
	halfSin := make([]float64, halfK+1)
	fullAngle := math.Pi / float64(n)
	for j := 0; j <= halfK; j++ {
		s, c := math.Sincos(fullAngle * float64(j))
		halfCos[j] = c
		halfSin[j] = s
	}
	plan := &fftPlan{n: n, bitrev: bitrev, twCos: twCos, twSin: twSin, halfCos: halfCos, halfSin: halfSin}
	actual, _ := fftPlans.LoadOrStore(n, plan)
	return actual.(*fftPlan)
}

func fftRadix2(re, im []float64, plan *fftPlan, inverse bool) {
	n := plan.n
	bitrev := plan.bitrev
	for i := range n {
		j := bitrev[i]
		if i < j {
			re[i], re[j] = re[j], re[i]
			im[i], im[j] = im[j], im[i]
		}
	}
	twCos, twSin := plan.twCos, plan.twSin
	if !inverse {
		for step := 2; step <= n; step <<= 1 {
			half := step >> 1
			for start := 0; start < n; start += step {
				for j := range half {
					u := start + j
					v := u + half
					wr, wi := twCos[half+j], twSin[half+j]
					vr, vi := re[v], im[v]
					tr := wr*vr - wi*vi
					ti := wr*vi + wi*vr
					ur, ui := re[u], im[u]
					re[u], im[u] = ur+tr, ui+ti
					re[v], im[v] = ur-tr, ui-ti
				}
			}
		}
	} else {
		for step := 2; step <= n; step <<= 1 {
			half := step >> 1
			for start := 0; start < n; start += step {
				for j := range half {
					u := start + j
					v := u + half
					wr, wi := twCos[half+j], -twSin[half+j]
					vr, vi := re[v], im[v]
					tr := wr*vr - wi*vi
					ti := wr*vi + wi*vr
					ur, ui := re[u], im[u]
					re[u], im[u] = ur+tr, ui+ti
					re[v], im[v] = ur-tr, ui-ti
				}
			}
		}
	}
}

func fundamentalLag(difference []float64, lag int, value float64, minLag int) (int, float64) {
	for divisor := 4; divisor >= 2; divisor-- {
		center := float64(lag) / float64(divisor)
		low := max(minLag, int(math.Floor(center*0.96)))
		high := min(len(difference)-2, int(math.Ceil(center*1.04)))
		candidate, candidateValue := 0, math.Inf(1)
		for index := max(low, 1); index <= high; index++ {
			if difference[index] < candidateValue && difference[index] <= difference[index-1] && difference[index] <= difference[index+1] {
				candidate, candidateValue = index, difference[index]
			}
		}
		if candidate > 0 && candidateValue <= value*1.5+0.1 {
			return candidate, candidateValue
		}
	}
	return lag, value
}

func frames(ms float64, sampleRate int) int { return int(math.Round(ms * float64(sampleRate) / 1000)) }
