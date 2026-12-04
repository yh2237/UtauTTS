//go:build !js

package classic

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/yh2237/UtauTTS/internal/render/base"
	"github.com/yh2237/audiodsp/wav"
)

type externalWavtoolItem struct {
	alias              string
	inputWAV           string
	positionMS         float64
	skipMS             float64
	durationMS         float64
	durationCorrection float64
	tempo              float64
	envelope           []base.EnvelopePoint
	overlapMS          float64
	noteStartMS        float64
}

func runExternalWavtoolSequence(ctx context.Context, wavtoolPath, outputWAV string, items []externalWavtoolItem) (*wav.PCM, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	items, err := stageWavtoolInputs(filepath.Dir(outputWAV), items)
	if err != nil {
		return nil, err
	}
	if err := writeWavtoolBatch(outputWAV, items); err != nil {
		return nil, err
	}
	// 先頭ユニットの開始位置に無音余白（leadingMSや先頭ポーズ）がある場合、TargetF0と時刻を揃えるためRを先頭に挿入する。
	if len(items) > 0 && items[0].positionMS > 1.0 {
		if err := invokeExternalWavtoolRest(ctx, wavtoolPath, outputWAV, items[0].positionMS, items[0].tempo); err != nil {
			return nil, fmt.Errorf("wavtool leading rest before %q: %w", items[0].alias, err)
		}
	}
	cursorMS := 0.0
	for i, item := range items {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		// 前のユニット終端と次ユニット開始の間に休止（無音）があればRを挟む。
		gapMS := item.noteStartMS - cursorMS
		if i > 0 && gapMS > 1.0 {
			if err := invokeExternalWavtoolRest(ctx, wavtoolPath, outputWAV, gapMS, item.tempo); err != nil {
				return nil, fmt.Errorf("wavtool rest before %q: %w", item.alias, err)
			}
		}
		durationTicks := item.durationMS * item.tempo * 480.0 / 60000.0
		duration := formatUtauNumber(durationTicks) + "@" + formatUtauNumber(item.tempo)
		if item.durationCorrection >= 0 {
			duration += "+"
		}
		duration += formatUtauNumber(item.durationCorrection)
		if err := invokeExternalWavtool(ctx, wavtoolPath, outputWAV, item.inputWAV, item.skipMS, duration, item.envelope, item.overlapMS); err != nil {
			return nil, fmt.Errorf("wavtool unit %q: %w", item.alias, err)
		}
		cursorMS = item.noteStartMS + item.durationMS
	}
	if err := finalizeExternalWavtoolOutput(outputWAV); err != nil {
		return nil, err
	}
	pcm, err := wav.ReadFile(outputWAV)
	if err != nil {
		return nil, fmt.Errorf("read external wavtool output: %w", err)
	}
	return base.ToMono(pcm), nil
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

// writeWavtoolBatchは、UTAUのtemp.batと同じ形でノートの一覧を出力の横に置く。
// moresamplerはこれを読み、最後のノートで合成してWAVを書く。
func writeWavtoolBatch(outputWAV string, items []externalWavtoolItem) error {
	var b strings.Builder
	b.WriteString("@set output=\"" + outputWAV + "\"\r\n")
	for _, item := range items {
		b.WriteString("@set temp=\"" + item.inputWAV + "\"\r\n")
	}
	return os.WriteFile(filepath.Join(filepath.Dir(outputWAV), "temp.bat"), []byte(b.String()), 0o600)
}

func invokeExternalWavtoolRest(ctx context.Context, executable, output string, gapMS, tempo float64) error {
	durationTicks := gapMS * tempo * 480.0 / 60000.0
	duration := formatUtauNumber(durationTicks) + "@" + formatUtauNumber(tempo) + "+0"
	args := []string{output, "R", "0", duration, "0", "0", "0", "0", "0", "0", "0", "0", "0", "0", "0"}
	return execWavtool(ctx, executable, args)
}

func invokeExternalWavtool(ctx context.Context, executable, output, input string, skipMS float64, duration string, points []base.EnvelopePoint, overlapMS float64) error {
	if len(points) != 5 {
		return fmt.Errorf("wavtool envelope needs 5 points; got %d", len(points))
	}
	percent := func(value float64) string { return formatUtauNumber(value * 100.0) }
	args := []string{
		output, input, formatUtauNumber(skipMS), duration,
		"0",
		formatUtauNumber(points[1].XMS - points[0].XMS),
		formatUtauNumber(points[4].XMS - points[3].XMS),
		percent(points[0].Y), percent(points[1].Y), percent(points[3].Y), percent(points[4].Y),
		formatUtauNumber(overlapMS), "0",
		formatUtauNumber(points[2].XMS - points[1].XMS), percent(points[2].Y),
	}
	return execWavtool(ctx, executable, args)
}

func execWavtool(ctx context.Context, executable string, args []string) error {
	cmdCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(cmdCtx, executable, args...)
	cmd.Dir = filepath.Dir(args[0])
	configureCommand(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		detail := strings.TrimSpace(string(out))
		if detail != "" {
			return fmt.Errorf("%w: %s", err, detail)
		}
		return err
	}
	return nil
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
