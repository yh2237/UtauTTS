//go:build !js

package classic

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// resamplerArgsはUTAU標準13引数のリサンプラー呼び出しパラメータ。
type resamplerArgs struct {
	input       string
	output      string
	tone        int
	velocity    int
	flags       string
	offsetMS    float64
	requiredMS  float64
	consonantMS float64
	cutoffMS    float64
	volume      int
	modulation  int
	tempo       float64
	pitches     []int
}

func (a resamplerArgs) commandLine() []string {
	return []string{
		a.input,
		a.output,
		midiToneName(a.tone),
		strconv.Itoa(a.velocity),
		a.flags,
		formatUtauNumber(a.offsetMS),
		formatUtauNumber(a.requiredMS),
		formatUtauNumber(a.consonantMS),
		formatUtauNumber(a.cutoffMS),
		strconv.Itoa(a.volume),
		strconv.Itoa(a.modulation),
		"!" + formatUtauNumber(a.tempo),
		encodeUtauPitch(a.pitches),
	}
}

func (a resamplerArgs) cacheKey() string {
	return strings.Join([]string{
		a.input,
		midiToneName(a.tone),
		strconv.Itoa(a.velocity),
		a.flags,
		formatUtauNumber(a.offsetMS),
		formatUtauNumber(a.requiredMS),
		formatUtauNumber(a.consonantMS),
		formatUtauNumber(a.cutoffMS),
		strconv.Itoa(a.volume),
		strconv.Itoa(a.modulation),
		formatUtauNumber(a.tempo),
		encodeUtauPitch(a.pitches),
	}, "\x00")
}

type resamplerJob struct {
	alias string
	args  resamplerArgs
}

// runResamplerJobsは同一パラメータのジョブを重複排除しつつ永続ディスクキャッシュを参照し、
// 未キャッシュ分だけを並列ワーカーで外部リサンプラー実行する。
// 戻り値のスライスはjobsと同じ長さで、各ジョブが出力したWAVパスを持つ。
// releaseを呼ぶまで、それらのWAVはキャッシュの掃除で消えない。
func runResamplerJobs(ctx context.Context, resamplerPath string, jobs []resamplerJob) (outputs []string, release func(), err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	cacheDir := resamplerCacheDir()
	keys := newCacheKeys()
	var unpins []func()
	releaseAll := func() {
		for _, unpin := range unpins {
			unpin()
		}
	}
	release = releaseAll
	defer func() {
		if err != nil {
			releaseAll()
		}
	}()
	type pendingJob struct {
		index   int
		diskKey string
	}
	uniqueJobs := make([]pendingJob, 0, len(jobs))
	keyToFirstIdx := make(map[string]int, len(jobs))
	sameAsIdx := make([]int, len(jobs))
	outputs = make([]string, len(jobs))
	for i, job := range jobs {
		sameAsIdx[i] = -1
		diskKey := keys.key(resamplerPath, job.args)
		if firstIdx, ok := keyToFirstIdx[diskKey]; ok {
			sameAsIdx[i] = firstIdx
			continue
		}
		keyToFirstIdx[diskKey] = i
		if cacheDir != "" {
			unpins = append(unpins, pinCachedFile(filepath.Join(cacheDir, diskKey+".wav")))
		}
		if cachedPath, hit := lookupResamplerCache(cacheDir, diskKey); hit {
			outputs[i] = cachedPath
			continue
		}
		outputs[i] = job.args.output
		uniqueJobs = append(uniqueJobs, pendingJob{index: i, diskKey: diskKey})
	}
	if len(uniqueJobs) == 0 {
		for i, src := range sameAsIdx {
			if src >= 0 {
				outputs[i] = outputs[src]
			}
		}
		return outputs, release, nil
	}

	workers := runtime.NumCPU()
	if workers > 6 {
		workers = 6
	}
	if workers < 1 {
		workers = 1
	}
	if len(uniqueJobs) < workers {
		workers = len(uniqueJobs)
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	queue := make(chan pendingJob, len(uniqueJobs))
	for _, item := range uniqueJobs {
		queue <- item
	}
	close(queue)

	var (
		wg       sync.WaitGroup
		errMu    sync.Mutex
		firstErr error
	)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for item := range queue {
				if runCtx.Err() != nil {
					return
				}
				job := jobs[item.index]
				if err := invokeResampler(runCtx, resamplerPath, job.args); err != nil {
					errMu.Lock()
					if firstErr == nil {
						firstErr = fmt.Errorf("resample unit %q: %w", job.alias, err)
						cancel()
					}
					errMu.Unlock()
					return
				}
				outputs[item.index] = storeResamplerCache(cacheDir, item.diskKey, job.args.output)
			}
		}()
	}
	wg.Wait()
	if firstErr != nil {
		return nil, nil, firstErr
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	for i, src := range sameAsIdx {
		if src >= 0 {
			outputs[i] = outputs[src]
		}
	}
	return outputs, release, nil
}

func invokeResampler(ctx context.Context, executable string, args resamplerArgs) error {
	cmdCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	cmd, err := toolCommand(cmdCtx, executable, filepath.Dir(executable), args.commandLine())
	if err != nil {
		return err
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		detail := strings.TrimSpace(string(out))
		if detail != "" {
			return fmt.Errorf("%w: %s", err, detail)
		}
		return err
	}
	if info, statErr := os.Stat(args.output); statErr != nil || info.IsDir() || info.Size() == 0 {
		detail := strings.TrimSpace(string(out))
		if detail != "" {
			return fmt.Errorf("resampler did not produce output WAV: %s", detail)
		}
		return fmt.Errorf("resampler did not produce output WAV %q", args.output)
	}
	return nil
}

func utauPitchIntervalMS(tempo float64) float64 {
	return 60000.0 / tempo * 5.0 / 480.0
}

// 最短の10進表記にする。固定小数桁（250.000000等）を解釈できないリサンプラー（hifisampler等）への対策。
func formatUtauNumber(value float64) string {
	if math.Abs(value) < 1e-9 {
		return "0"
	}
	return strconv.FormatFloat(value, 'f', -1, 64)
}

func midiFrequency(tone int) float64 {
	return 440.0 * math.Pow(2, float64(tone-69)/12.0)
}

func midiToneName(tone int) string {
	tone = max(0, min(127, tone))
	names := [...]string{"C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"}
	return names[tone%12] + strconv.Itoa(tone/12-1)
}

func encodeUtauPitch(values []int) string {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	encodeOne := func(value int) string {
		value = max(-2048, min(2047, value))
		if value < 0 {
			value += 4096
		}
		return string([]byte{alphabet[(value>>6)&0x3f], alphabet[value&0x3f]})
	}
	var builder strings.Builder
	last, duplicates := "", 0
	for _, value := range values {
		encoded := encodeOne(value)
		if encoded == last {
			duplicates++
			continue
		}
		if duplicates > 0 {
			fmt.Fprintf(&builder, "#%d#", duplicates)
			duplicates = 0
		}
		builder.WriteString(encoded)
		last = encoded
	}
	if duplicates > 0 {
		fmt.Fprintf(&builder, "#%d#", duplicates)
	}
	return builder.String()
}
