package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/yh2237/UtauTTS/cmd/tools/internal/toolutil"
	"github.com/yh2237/UtauTTS/cmd/tools/training/internal/f0cache"
	"github.com/yh2237/audiodsp/wav"
)

func median(x []float64) float64 {
	if len(x) == 0 {
		return 0
	}
	a := append([]float64(nil), x...)
	sort.Float64s(a)
	n := len(a)
	if n%2 == 1 {
		return a[n/2]
	}
	return (a[n/2-1] + a[n/2]) * .5
}
func interpolateF0(track []float64, times []float64, step float64) []float64 {
	return f0cache.Interpolate(track, times, step)
}
func internalF0(r record, step float64) ([]float64, error) {
	path := strings.ReplaceAll(r.AudioPath, "\\", string(filepath.Separator))
	pcm, e := wav.ReadFile(path)
	if e != nil {
		return nil, e
	}
	ns := len(pcm.Data) / pcm.Channels
	samples := make([]float64, ns)
	for i := range samples {
		for c := 0; c < pcm.Channels; c++ {
			samples[i] += float64(pcm.Data[i*pcm.Channels+c]) / 32768
		}
		samples[i] /= float64(pcm.Channels)
	}
	return f0cache.Autocorrelation(samples, pcm.SampleRate, step), nil
}
func loadF0Source(r record, step float64, cache string, times []float64, source, worldPath string) ([]float64, error) {
	tag := "internal_autocorrelation"
	if source == "world" {
		tag = f0cache.WorldHarvest
	}
	path := cachePathTag(cache, r, step, tag)
	if x, e := npyF64(path); e == nil && len(x) == len(times) {
		return x, nil
	}
	var track []float64
	var e error
	if source == "world" {
		track, e = f0cache.WorldF0(r.AudioPath, step, worldPath)
	} else {
		track, e = internalF0(r, step)
	}
	if e != nil {
		return nil, e
	}
	out := interpolateF0(track, times, step)
	for i, t := range times {
		if r.Tokens[tokenAt(r.Tokens, t)].Pause {
			out[i] = 0
		}
	}
	if e = os.MkdirAll(cache, 0755); e != nil {
		return nil, e
	}
	if e = writeNPY(path, out); e != nil {
		return nil, e
	}
	return out, nil
}
func writeNPY(path string, x []float64) error {
	if _, e := os.Stat(path); e == nil {
		return fmt.Errorf("refusing to overwrite %s", path)
	}
	f, e := toolutil.CreateExclusive(path)
	if e != nil {
		return e
	}
	defer f.Close()
	return f0cache.WriteNPY(f, x, 16)
}
func targetF0(f0 []float64, mask []bool, step, smooth, low, high float64) []float32 {
	n := len(f0)
	macro := make([]float64, n)
	for a := 0; a < n; {
		if !mask[a] {
			a++
			continue
		}
		b := a + 1
		for b < n && mask[b] {
			b++
		}
		var measured []int
		for i := a; i < b; i++ {
			if f0[i] > 0 {
				measured = append(measured, i)
			}
		}
		if len(measured) > 0 {
			logs := make([]float64, b-a)
			for i := a; i < b; i++ {
				if i <= measured[0] {
					logs[i-a] = math.Log(f0[measured[0]])
				} else if i >= measured[len(measured)-1] {
					logs[i-a] = math.Log(f0[measured[len(measured)-1]])
				} else {
					j := sort.SearchInts(measured, i)
					l, h := measured[j-1], measured[j]
					w := float64(i-l) / float64(h-l)
					logs[i-a] = math.Log(f0[l])*(1-w) + math.Log(f0[h])*w
				}
			}
			width := min(len(logs), max(1, int(math.Round(smooth/math.Max(step, 1e-6)))))
			if width%2 == 0 {
				width = max(1, width-1)
			}
			for i := a; i < b; i++ {
				sum := 0.0
				for k := -width / 2; k <= width/2; k++ {
					ix := max(0, min(len(logs)-1, i-a+k))
					sum += logs[ix]
				}
				macro[i] = math.Exp(sum / float64(width))
			}
		}
		a = b
	}
	var voiced []float64
	for i, v := range macro {
		if mask[i] && v > 0 {
			voiced = append(voiced, v)
		}
	}
	baseline := median(voiced)
	if baseline == 0 {
		baseline = 200
	}
	target := make([]float64, n)
	var active []float64
	for i, v := range macro {
		if mask[i] && v > 0 {
			target[i] = 1200 * math.Log2(v/baseline)
			active = append(active, target[i])
		}
	}
	center := median(active)
	out := make([]float32, n)
	for i, v := range macro {
		if mask[i] && v > 0 {
			out[i] = float32(math.Max(low, math.Min(high, target[i]-center)) / math.Max(1, math.Max(math.Abs(low), math.Abs(high))))
		}
	}
	return out
}
func prepareRecordSource(r record, names map[string]int, step, smooth, low, high float64, cache, source, worldPath string) (example, error) {
	times := timeGrid(r, step)
	f0, e := loadF0Source(r, step, cache, times, source, worldPath)
	if e != nil {
		return example{}, fmt.Errorf("%s: %w", r.ID, e)
	}
	mask := make([]bool, len(times))
	for i, t := range times {
		mask[i] = !r.Tokens[tokenAt(r.Tokens, t)].Pause
	}
	target := targetF0(f0, mask, step, smooth, low, high)
	for i, v := range f0 {
		if v <= 0 && target[i] == 0 { // targetF0 fills an entire voiced phrase; an all-unvoiced phrase stays masked out.
			a := i
			for a > 0 && mask[a-1] {
				a--
			}
			b := i
			for b+1 < len(mask) && mask[b+1] {
				b++
			}
			voiced := false
			for j := a; j <= b; j++ {
				if f0[j] > 0 {
					voiced = true
					break
				}
			}
			if !voiced {
				mask[i] = false
			}
		}
	}
	var sparse []featureValue
	start, end := times[0]-step*.5, times[len(times)-1]+step*.5
	for i, t := range times {
		for name, value := range frameFeatures(r, tokenAt(r.Tokens, t), t, start, end) {
			if col, ok := names[name]; ok && !math.IsNaN(value) && !math.IsInf(value, 0) {
				sparse = append(sparse, featureValue{i, col, float32(value)})
			}
		}
	}
	return example{r.ID, sparse, target, mask, len(times)}, nil
}
