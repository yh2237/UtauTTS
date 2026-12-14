//go:build !js

package classic

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yh2237/UtauTTS/internal/pan"
	"github.com/yh2237/UtauTTS/internal/render/base"
	"github.com/yh2237/audiodsp/wav"
)

type externalWavtoolItem struct {
	resampler          string
	args               resamplerArgs
	alias              string
	inputWAV           string
	positionMS         float64
	skipMS             float64
	durationMS         float64
	durationCorrection float64
	tempo              float64
	envelope           []base.EnvelopePoint
	overlapMS          float64
}

func runExternalWavtoolSequence(ctx context.Context, wavtoolPath, outputWAV string, items []externalWavtoolItem) (*wav.PCM, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	items, err := stageWavtoolInputs(filepath.Dir(outputWAV), items)
	if err != nil {
		return nil, err
	}
	runner, err := newToolRunner(ctx, wavtoolPath, filepath.Dir(outputWAV))
	if err != nil {
		return nil, err
	}
	defer runner.close()
	if err := writeWavtoolBatch(runner, outputWAV, items); err != nil {
		return nil, err
	}
	headMS, rests := wavtoolRests(items)
	for i, item := range items {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if rests[i] > 0 {
			if err := invokeExternalWavtoolRest(ctx, runner, outputWAV, rests[i], item.tempo); err != nil {
				return nil, fmt.Errorf("wavtool rest before %q: %w", item.alias, err)
			}
		}
		durationTicks := item.durationMS * item.tempo * 480.0 / 60000.0
		duration := formatUtauNumber(durationTicks) + "@" + formatUtauNumber(item.tempo)
		if item.durationCorrection >= 0 {
			duration += "+"
		}
		duration += formatUtauNumber(item.durationCorrection)
		if err := invokeExternalWavtool(ctx, runner, outputWAV, item.inputWAV, item.skipMS, duration, item.envelope, item.overlapMS); err != nil {
			return nil, fmt.Errorf("wavtool unit %q: %w", item.alias, err)
		}
	}
	if err := finalizeExternalWavtoolOutput(outputWAV); err != nil {
		return nil, err
	}
	pcm, err := wav.ReadFile(outputWAV)
	if err != nil {
		return nil, fmt.Errorf("read external wavtool output: %w", err)
	}
	mono := base.ToMono(pcm)
	if skip := min(base.MsToFrames(headMS, mono.SampleRate), len(mono.Data)); skip > 0 {
		mono.Data = mono.Data[skip:]
	}
	return mono, nil
}

// runExternalWavtoolStereoは、UTAUのWavtoolにパンがないため、エンベロープの音量に左右の倍率をかけて
// 左右それぞれでWavtoolを動かし、ステレオにする。
func runExternalWavtoolStereo(ctx context.Context, wavtoolPath, dir string, items []externalWavtoolItem, pans []float64) (*wav.PCM, error) {
	var outputs [2]*wav.PCM
	for channel, name := range []string{"left", "right"} {
		channelDir := filepath.Join(dir, name)
		if err := os.MkdirAll(channelDir, 0o700); err != nil {
			return nil, err
		}
		scaled := append([]externalWavtoolItem(nil), items...)
		for i := range scaled {
			left, right := pan.Gains(pans[i])
			gain := left
			if channel == 1 {
				gain = right
			}
			scaled[i].envelope = append([]base.EnvelopePoint(nil), items[i].envelope...)
			for point := range scaled[i].envelope {
				scaled[i].envelope[point].Y *= gain
			}
		}
		output, err := runExternalWavtoolSequence(ctx, wavtoolPath, filepath.Join(channelDir, "phrase.wav"), scaled)
		if err != nil {
			return nil, err
		}
		outputs[channel] = output
	}
	left, right := outputs[0], outputs[1]
	if right.SampleRate != left.SampleRate {
		right = base.ResampleRate(right, left.SampleRate)
	}
	frames := max(len(left.Data), len(right.Data))
	data := make([]int16, 2*frames)
	for i := range frames {
		if i < len(left.Data) {
			data[2*i] = left.Data[i]
		}
		if i < len(right.Data) {
			data[2*i+1] = right.Data[i]
		}
	}
	return &wav.PCM{SampleRate: left.SampleRate, Channels: 2, Data: data}, nil
}

// wavtoolRestsは、各ノートの前に挟む休符の長さを返す。
// Wavtoolはノートを「出力の末尾−先行発声の重なり」に置き、長さは「ノート長＋補正」だけ伸ばす。
// それをなぞって、ノートの頭（positionMS）が時刻どおりに来るように休符を決める。
// 先頭のノートの頭が0より前なら、その分（headMS）だけ後ろへずらして書き、読み込んだ後で切る。
func wavtoolRests(items []externalWavtoolItem) (headMS float64, rests []float64) {
	rests = make([]float64, len(items))
	if len(items) == 0 {
		return 0, rests
	}
	headMS = max(0, -items[0].positionMS)
	endMS := 0.0
	for i, item := range items {
		startMS := item.positionMS + headMS
		if gap := startMS - (endMS - item.overlapMS); gap > 1.0 {
			rests[i] = gap
			endMS += gap
		}
		endMS += item.durationMS + item.durationCorrection - item.overlapMS
	}
	return headMS, rests
}

// stageWavtoolInputsは、ノートごとに別の名前で入力をコピーする。
// moresamplerは入力のパスで最後のノートを判定するため、同じキャッシュを2回渡すと途中で合成を終えてしまう。
func stageWavtoolInputs(dir string, items []externalWavtoolItem) ([]externalWavtoolItem, error) {
	staged := append([]externalWavtoolItem(nil), items...)
	for i := range staged {
		target := filepath.Join(dir, fmt.Sprintf("note-%04d.wav", i))
		for _, suffix := range append([]string{""}, sidecarSuffixes(staged[i].inputWAV)...) {
			if err := copyFileAtomic(staged[i].inputWAV+suffix, target+suffix); err != nil {
				return nil, fmt.Errorf("stage wavtool input %q: %w", staged[i].alias, err)
			}
		}
		staged[i].inputWAV = target
	}
	return staged, nil
}

func writeWavtoolBatch(runner toolRunner, outputWAV string, items []externalWavtoolItem) error {
	var b strings.Builder
	set := func(key, value string) {
		fmt.Fprintf(&b, "@set %s=%s\r\n", key, value)
	}
	quoted := func(value string) string {
		value = strings.NewReplacer("%", "%%", "\r", "", "\n", "", "\"", "").Replace(value)
		return "\"" + value + "\""
	}
	if len(items) > 0 {
		set("tempo", formatUtauNumber(items[0].tempo))
	}
	set("samples", "44100")
	set("cachedir", quoted(runner.path(filepath.Dir(outputWAV))))
	set("tool", quoted(runner.path(runner.executable)))
	set("output", quoted(runner.path(outputWAV)))
	for _, item := range items {
		args := item.args.commandLine()
		set("resamp", quoted(runner.path(item.resampler)))
		set("params", strings.Join(args[9:], " "))
		set("flag", quoted(item.args.flags))
		if len(item.envelope) == 5 {
			set("env", strings.Join(wavtoolEnvelope(item.envelope, item.overlapMS), " "))
		}
		set("stp", formatUtauNumber(item.skipMS))
		set("vel", args[3])
		set("temp", quoted(runner.path(item.inputWAV)))
	}
	return os.WriteFile(filepath.Join(filepath.Dir(outputWAV), "temp.bat"), []byte(b.String()), 0600)
}

func invokeExternalWavtoolRest(ctx context.Context, runner toolRunner, output string, gapMS, tempo float64) error {
	durationTicks := gapMS * tempo * 480.0 / 60000.0
	duration := formatUtauNumber(durationTicks) + "@" + formatUtauNumber(tempo) + "+0"
	args := []string{output, "R", "0", duration, "0", "0", "0", "0", "0", "0", "0", "0", "0", "0", "0"}
	_, err := runner.run(ctx, 5*time.Minute, filepath.Dir(output), args)
	return err
}

func invokeExternalWavtool(ctx context.Context, runner toolRunner, output, input string, skipMS float64, duration string, points []base.EnvelopePoint, overlapMS float64) error {
	if len(points) != 5 {
		return fmt.Errorf("wavtool envelope needs 5 points; got %d", len(points))
	}
	args := []string{output, input, formatUtauNumber(skipMS), duration}
	args = append(args, wavtoolEnvelope(points, overlapMS)...)
	_, err := runner.run(ctx, 5*time.Minute, filepath.Dir(output), args)
	return err
}

func wavtoolEnvelope(points []base.EnvelopePoint, overlapMS float64) []string {
	percent := func(value float64) string { return formatUtauNumber(value * 100.0) }
	return []string{
		"0",
		formatUtauNumber(points[1].XMS - points[0].XMS),
		formatUtauNumber(points[4].XMS - points[3].XMS),
		percent(points[0].Y), percent(points[1].Y), percent(points[3].Y), percent(points[4].Y),
		formatUtauNumber(overlapMS), "0",
		formatUtauNumber(points[2].XMS - points[1].XMS), percent(points[2].Y),
	}
}

func finalizeExternalWavtoolOutput(output string) error {
	if info, err := os.Stat(output); err == nil && !info.IsDir() && info.Size() > 0 {
		return nil
	}
	header, headerErr := os.ReadFile(output + ".whd")
	data, dataErr := os.ReadFile(output + ".dat")
	if headerErr != nil || dataErr != nil {
		return fmt.Errorf("external wavtool produced neither WAV nor whd/dat pair")
	}
	combined := make([]byte, 0, len(header)+len(data))
	combined = append(combined, header...)
	combined = append(combined, data...)
	if err := os.WriteFile(output, combined, 0o600); err != nil {
		return fmt.Errorf("combine external wavtool output: %w", err)
	}
	return nil
}
