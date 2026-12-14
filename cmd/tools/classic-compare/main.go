package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

var fields = [...]string{"tone", "velocity", "flags", "offset", "length", "consonant", "cutoff", "volume", "modulation", "tempo", "pitch"}

type call struct {
	Source string   `json:"source_sha256"`
	Engine string   `json:"engine_sha256"`
	Args   []string `json:"args"`
	Audio  string   `json:"-"`
}

func digest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func capture(args []string) error {
	root := os.Getenv("UTAUTTS_TRACE_DIR")
	exe := os.Getenv("UTAUTTS_TRACE_RESAMPLER")
	if !filepath.IsAbs(root) || !filepath.IsAbs(exe) {
		return errors.New("set UTAUTTS_TRACE_DIR and UTAUTTS_TRACE_RESAMPLER to absolute paths")
	}
	if os.Getenv("UTAUTTS_TRACE_ACTIVE") != "" {
		return errors.New("recursive resampler invocation")
	}
	src, err := digest(args[0])
	if err != nil {
		return err
	}
	engine, err := digest(exe)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return err
	}
	cmd := exec.Command(exe, args...)
	cmd.Env = append(os.Environ(), "UTAUTTS_TRACE_ACTIVE=1")
	cmd.Dir = filepath.Dir(exe)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return err
	}
	audio, err := os.ReadFile(args[1])
	if err != nil {
		return err
	}
	record, err := os.CreateTemp(root, "unit-*.json")
	if err != nil {
		return err
	}
	defer record.Close()
	if err := os.WriteFile(strings.TrimSuffix(record.Name(), ".json")+".wav", audio, 0600); err != nil {
		return err
	}
	return json.NewEncoder(record).Encode(call{Source: src, Engine: engine, Args: args[2:]})
}

func readCalls(dir string) ([]call, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var list []call
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), "unit-") || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var c call
		if json.Unmarshal(data, &c) != nil || len(c.Args) != len(fields) || c.Source == "" || c.Engine == "" {
			return nil, fmt.Errorf("invalid trace %s", path)
		}
		c.Audio = strings.TrimSuffix(path, ".json") + ".wav"
		list = append(list, c)
	}
	if len(list) == 0 {
		return nil, fmt.Errorf("no recorded calls in %s; check the renderer cache", dir)
	}
	return list, nil
}

func main() {
	args := os.Args[1:]
	if len(args) == len(fields)+2 {
		if err := capture(args); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		return
	}
	if len(args) != 2 {
		fmt.Fprintln(os.Stderr, `Usage: classic-compare REFERENCE CANDIDATE

Compare two WAV files or two trace directories. The first two resampler
arguments are file paths. Inputs are matched by SHA-256, outputs by PCM.

To record, set UTAUTTS_TRACE_RESAMPLER to the absolute path of the real
resampler and UTAUTTS_TRACE_DIR to a new absolute directory for each run.
Select this executable as the resampler. Use a cold cache and the same
voicebank, analysis files, resampler settings and flags in both applications.
The trace includes the resampled audio. Compare final WAVs separately.

Exit status: 0 equal, 1 different, 2 error.`)
		if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
			return
		}
		os.Exit(2)
	}
	var buf bytes.Buffer
	diff, err := compare(&buf, args[0], args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if _, err := buf.WriteTo(os.Stdout); err != nil {
		os.Exit(2)
	}
	if diff {
		os.Exit(1)
	}
}
