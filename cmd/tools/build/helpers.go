package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/yh2237/UtauTTS/internal/modelstore"
	"github.com/yh2237/UtauTTS/internal/prosody"
	"github.com/yh2237/UtauTTS/internal/safetensors"
)

const (
	defaultMaterialSymbolsUnicodes = "U+E925,U+E3C9,U+E6D0,U+E5D4,U+E5CD,U+E145,U+E037,U+E034,U+E047,U+E5D5,U+E166,U+E15A,U+E5D2"
	defaultMaterialSymbolsURL      = "https://raw.githubusercontent.com/google/material-design-icons/master/variablefont/MaterialSymbolsOutlined%5BFILL%2CGRAD%2Copsz%2Cwght%5D.ttf"
)

type installModelOptions struct {
	ModelPath   string
	DestDir     string
	ID          string
	DisplayName string
	Description string
}

func cmdInstallModel(root string, args []string) error {
	fs := flag.NewFlagSet("install-model", flag.ContinueOnError)
	modelPath := fs.String("model", "", "Source model file (JSON or safetensors)")
	destDir := fs.String("dest", filepath.Join(root, "models"), "Destination models directory")
	id := fs.String("id", "", "Migration model id (only for legacy JSON models without identity)")
	displayName := fs.String("display-name", "", "Migration display_name")
	description := fs.String("description", "", "Optional migration description")
	if err := fs.Parse(args); err != nil {
		return err
	}
	src := *modelPath
	if src == "" && fs.NArg() > 0 {
		src = fs.Arg(0)
	}
	if strings.TrimSpace(src) == "" {
		return fmt.Errorf("usage: go run ./cmd/tools/build install-model -model <path.json|path.safetensors> [-dest models] [-id ... -display-name ...]")
	}
	dst, model, err := installModel(installModelOptions{
		ModelPath:   src,
		DestDir:     *destDir,
		ID:          strings.TrimSpace(*id),
		DisplayName: strings.TrimSpace(*displayName),
		Description: strings.TrimSpace(*description),
	})
	if err != nil {
		return err
	}
	fmt.Printf("Installed model %s (%s): %s\n", model.DisplayName, model.ID, dst)
	return nil
}

func installModel(opts installModelOptions) (string, modelFile, error) {
	fail := func(err error) (string, modelFile, error) { return "", modelFile{}, err }
	data, err := os.ReadFile(opts.ModelPath)
	if err != nil {
		return fail(err)
	}
	migrate := opts.ID != "" || opts.DisplayName != "" || opts.Description != ""
	ext := ".json"
	if strings.EqualFold(filepath.Ext(opts.ModelPath), ".safetensors") {
		ext = ".safetensors"
		if migrate {
			return fail(errors.New("migration metadata arguments are only for JSON models"))
		}
		if _, _, err := safetensors.Read(data); err != nil {
			return fail(fmt.Errorf("%s: %w", opts.ModelPath, err))
		}
	} else {
		raw := strings.TrimPrefix(string(data), "\uFEFF")
		if migrate {
			if raw, err = migrateModelIdentity(raw, opts); err != nil {
				return fail(err)
			}
		}
		data = []byte(strings.TrimRight(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") + "\n")
	}

	if err := os.MkdirAll(opts.DestDir, 0o755); err != nil {
		return fail(err)
	}
	// 基準モデルを相対パスで参照するJSONも確かめられるよう、置き場所に写してから読む。
	tmp, err := os.CreateTemp(opts.DestDir, ".install-*"+ext)
	if err != nil {
		return fail(err)
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fail(err)
	}
	model, err := readModelFile(tmp.Name())
	if err == nil {
		err = model.validate()
	}
	if err == nil && ext == ".json" && model.Kind == modelstore.KindProsody {
		_, err = prosody.LoadModel(tmp.Name())
	}
	if err != nil {
		return fail(fmt.Errorf("%s: %w", opts.ModelPath, err))
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return fail(err)
	}
	dst := filepath.Join(opts.DestDir, model.ID+ext)
	return dst, model, os.Rename(tmp.Name(), dst)
}

func migrateModelIdentity(raw string, opts installModelOptions) (string, error) {
	var model modelFile
	if err := json.Unmarshal([]byte(raw), &model); err != nil {
		return "", fmt.Errorf("invalid model JSON: %w", err)
	}
	hasID, hasName := strings.TrimSpace(model.ID) != "", strings.TrimSpace(model.DisplayName) != ""
	if hasID && hasName {
		return "", errors.New("the source already has model identity; do not use migration metadata arguments")
	}
	if opts.ID == "" || opts.DisplayName == "" {
		return "", errors.New("migration requires both -id and -display-name")
	}
	var fields strings.Builder
	appendField := func(key, value string) {
		encoded, _ := json.Marshal(value)
		fmt.Fprintf(&fields, "\n  %q: %s,", key, encoded)
	}
	if !hasID {
		appendField("id", opts.ID)
	}
	if !hasName {
		appendField("display_name", opts.DisplayName)
	}
	if opts.Description != "" {
		appendField("description", opts.Description)
	}
	return strings.Replace(raw, "{", "{"+fields.String(), 1), nil
}

func cmdSubsetIcons(root string, args []string) error {
	fs := flag.NewFlagSet("subset-icons", flag.ContinueOnError)
	unicodes := fs.String("unicodes", defaultMaterialSymbolsUnicodes, "Comma-separated Unicode codepoints to retain")
	upstreamURL := fs.String("url", defaultMaterialSymbolsURL, "Upstream Material Symbols Outlined TTF URL")
	pythonFlag := fs.String("python", "", "Python executable with fonttools installed")
	outPath := fs.String("out", filepath.Join(root, "qt", "fonts", "MaterialSymbolsOutlined-subset.ttf"), "Output subset TTF path")
	if err := fs.Parse(args); err != nil {
		return err
	}

	pythonExe, err := resolvePython(root, *pythonFlag)
	if err != nil {
		return err
	}
	workDir := filepath.Join(os.TempDir(), "utautts-material-symbols")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		return err
	}
	upstreamFile := filepath.Join(workDir, "MaterialSymbolsOutlined-full.ttf")
	if err := downloadFile(*upstreamURL, upstreamFile); err != nil {
		return fmt.Errorf("download upstream icon font: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(*outPath), 0o755); err != nil {
		return err
	}
	if err := runCmd(root, nil, pythonExe, "-m", "fontTools.subset", upstreamFile,
		"--unicodes="+*unicodes,
		"--layout-features=",
		"--no-hinting",
		"--desubroutinize",
		"--output-file="+*outPath); err != nil {
		return fmt.Errorf("fontTools.subset failed: %w", err)
	}
	info, err := os.Stat(*outPath)
	if err != nil {
		return err
	}
	fmt.Printf("Wrote %s (%d bytes)\n", *outPath, info.Size())
	fmt.Println("Update licenses/MATERIAL-SYMBOLS.txt if the glyph set changed.")
	return nil
}
