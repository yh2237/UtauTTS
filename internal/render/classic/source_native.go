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
)

var analysisSuffixes = []string{
	"_wav.frq", ".wav.llsm", ".wav.uspec", ".wav.dio", ".wav.star", ".wav.platinum",
	".wav.frc", ".wav.pmk", ".wav.vs4ufrq", ".rudb", ".sc.npz", ".sc", "_wav.sc", "_hnsep", ".hifi.npz",
}

func stageResamplerInput(ctx context.Context, executable string, args resamplerArgs, files []string) error {
	dir, err := os.MkdirTemp(filepath.Dir(args.output), "src-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	input := args.input
	stem := strings.TrimSuffix(input, filepath.Ext(input))
	tmpStem := filepath.Join(dir, "src")
	args.input = tmpStem + ".wav"
	if err := copyFileAtomic(input, args.input); err != nil {
		return fmt.Errorf("copy source %q: %w", input, err)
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
	if err := invokeResampler(ctx, executable, args); err != nil {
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
