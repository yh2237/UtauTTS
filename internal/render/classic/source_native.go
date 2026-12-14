//go:build !js

package classic

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/yh2237/audiodsp/audio"
	"github.com/yh2237/audiodsp/wav"
)

var analysisSuffixes = []string{
	"_wav.frq", ".wav.llsm", ".wav.uspec", ".wav.dio", ".wav.star", ".wav.platinum",
	".wav.frc", ".wav.pmk", ".wav.vs4ufrq", ".rudb", ".sc.npz", ".sc", "_wav.sc", "_hnsep", ".hifi.npz",
}

type sourceID struct {
	singer, set, file uint32
}

func newSourceID(bank, oto, input string) sourceID {
	set := ""
	if bank != "" && oto != "" {
		if rel, err := filepath.Rel(bank, filepath.Dir(oto)); err == nil && rel != "." {
			set = rel
		}
	}
	hash := func(s string) uint32 { return xxh32([]byte(s)) }
	return sourceID{hash(filepath.Base(bank)), hash(set), hash(input)}
}

func (id sourceID) stem() string {
	return fmt.Sprintf("src-%08x-%08x-%08x", id.singer, id.set, id.file)
}

func stageResamplerInput(ctx context.Context, runner toolRunner, args resamplerArgs, files []string) error {
	dir := filepath.Dir(args.output)
	if err := os.Mkdir(dir, 0700); err != nil {
		return err
	}

	input := args.input
	stem := strings.TrimSuffix(input, filepath.Ext(input))
	tmpStem := filepath.Join(dir, args.sourceID.stem())
	args.input = tmpStem + ".wav"
	if err := prepareSourceWAV(ctx, input, args.input); err != nil {
		return fmt.Errorf("prepare source %q: %w", input, err)
	}
	var missing []string
	for _, suffix := range slices.Concat(analysisSuffixes, files) {
		if suffix == "" || strings.ContainsAny(suffix, "/\\:") || strings.EqualFold(suffix, ".wav") {
			continue
		}
		err := copyFileAtomic(stem+suffix, tmpStem+suffix)
		if errors.Is(err, os.ErrNotExist) {
			missing = append(missing, suffix)
			continue
		}
		if err != nil {
			return fmt.Errorf("copy analysis %q: %w", stem+suffix, err)
		}
	}
	if err := invokeResampler(ctx, runner, args); err != nil {
		return err
	}
	for _, suffix := range missing {
		publishAnalysis(tmpStem+suffix, stem+suffix)
	}
	return nil
}

func publishAnalysis(src, dst string) {
	info, err := os.Lstat(src)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return
	}
	in, err := os.Open(src)
	if err != nil {
		return
	}
	defer in.Close()
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".utautts-analysis-*")
	if err != nil {
		return
	}
	defer os.Remove(tmp.Name())
	n, err := io.Copy(tmp, in)
	if closeErr := tmp.Close(); err == nil && closeErr == nil && n == info.Size() {
		_ = os.Link(tmp.Name(), dst)
	}
}

func prepareSourceWAV(ctx context.Context, src, dst string) error {
	ext := strings.ToLower(filepath.Ext(src))
	if ext == ".wav" {
		return copyFileAtomic(src, dst)
	}
	pcm, err := audio.ReadFileContext(ctx, src)
	if err != nil {
		return err
	}
	return wav.WriteFile(dst, pcm)
}
