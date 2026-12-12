package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	defaultMaterialSymbolsUnicodes = "U+E925,U+E3C9,U+E6D0,U+E5D4,U+E5CD,U+E145,U+E037,U+E034,U+E047,U+E5D5,U+E166,U+E15A,U+E5D2"
	defaultMaterialSymbolsURL      = "https://raw.githubusercontent.com/google/material-design-icons/master/variablefont/MaterialSymbolsOutlined%5BFILL%2CGRAD%2Copsz%2Cwght%5D.ttf"
)

var (
	modelIDPattern       = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	licenseNoticePattern = regexp.MustCompile(`^licenses/[^/\\]+(?:/[^/\\]+)*$`)
	dotSegmentPattern    = regexp.MustCompile(`(^|/)\.\.?(/|$)`)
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
	modelPath := fs.String("model", "", "Source prosody model JSON file")
	destDir := fs.String("dest", filepath.Join(root, "models"), "Destination models directory")
	id := fs.String("id", "", "Migration model id (only for legacy models without identity)")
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
		return fmt.Errorf("usage: go run ./cmd/tools/build install-model -model <path.json> [-dest models] [-id ... -display-name ...]")
	}
	dst, modelID, name, err := installProsodyModel(installModelOptions{
		ModelPath:   src,
		DestDir:     *destDir,
		ID:          *id,
		DisplayName: *displayName,
		Description: *description,
	})
	if err != nil {
		return err
	}
	fmt.Printf("Installed model %s (%s): %s\n", name, modelID, dst)
	return nil
}

func installProsodyModel(opts installModelOptions) (dstPath, modelID, displayName string, err error) {
	srcPath, err := filepath.Abs(opts.ModelPath)
	if err != nil {
		return "", "", "", err
	}
	destRoot, err := filepath.Abs(opts.DestDir)
	if err != nil {
		return "", "", "", err
	}
	rawBytes, err := os.ReadFile(srcPath)
	if err != nil {
		return "", "", "", err
	}
	raw := strings.TrimPrefix(string(rawBytes), "\uFEFF")

	var model map[string]any
	if err := json.Unmarshal([]byte(raw), &model); err != nil {
		return "", "", "", fmt.Errorf("invalid model JSON: %w", err)
	}
	strField := func(m map[string]any, key string) string {
		v, _ := m[key].(string)
		return v
	}

	migrateIdentity := strings.TrimSpace(opts.ID) != "" ||
		strings.TrimSpace(opts.DisplayName) != "" ||
		strings.TrimSpace(opts.Description) != ""
	if migrateIdentity && strings.TrimSpace(strField(model, "id")) != "" && strings.TrimSpace(strField(model, "display_name")) != "" {
		return "", "", "", fmt.Errorf("the source already has model identity; do not use migration metadata arguments")
	}
	if migrateIdentity {
		if strings.TrimSpace(opts.ID) == "" || strings.TrimSpace(opts.DisplayName) == "" {
			return "", "", "", fmt.Errorf("migration requires both -id and -display-name")
		}
		var injected []string
		appendField := func(k, v string) error {
			kb, err := json.Marshal(k)
			if err != nil {
				return err
			}
			vb, err := json.Marshal(v)
			if err != nil {
				return err
			}
			injected = append(injected, fmt.Sprintf("  %s: %s", string(kb), string(vb)))
			return nil
		}
		if strings.TrimSpace(strField(model, "id")) == "" {
			if err := appendField("id", opts.ID); err != nil {
				return "", "", "", err
			}
		}
		if strings.TrimSpace(strField(model, "display_name")) == "" {
			if err := appendField("display_name", opts.DisplayName); err != nil {
				return "", "", "", err
			}
		}
		if strings.TrimSpace(opts.Description) != "" {
			if err := appendField("description", opts.Description); err != nil {
				return "", "", "", err
			}
		}
		brace := strings.IndexByte(raw, '{')
		if brace < 0 {
			return "", "", "", fmt.Errorf("the model JSON does not start with an object")
		}
		raw = raw[:brace+1] + "\n" + strings.Join(injected, ",\n") + "," + raw[brace+1:]
		model = nil
		if err := json.Unmarshal([]byte(raw), &model); err != nil {
			return "", "", "", fmt.Errorf("failed to parse migrated model JSON: %w", err)
		}
	}

	modelID = strField(model, "id")
	displayName = strField(model, "display_name")
	if strings.TrimSpace(modelID) == "" {
		return "", "", "", fmt.Errorf("the model does not contain a stable id")
	}
	if strings.TrimSpace(displayName) == "" {
		return "", "", "", fmt.Errorf("the model does not contain display_name")
	}
	if !modelIDPattern.MatchString(modelID) {
		return "", "", "", fmt.Errorf("invalid model id: %s", modelID)
	}
	if strings.TrimSpace(strField(model, "license")) == "" {
		return "", "", "", fmt.Errorf("the model must contain a license description")
	}

	var notices []string
	if rawNotices, ok := model["license_notices"].([]any); ok {
		for _, item := range rawNotices {
			s, ok := item.(string)
			if !ok {
				return "", "", "", fmt.Errorf("the model license_notices entries must be strings")
			}
			notices = append(notices, s)
		}
	} else if single := strField(model, "license_notice"); strings.TrimSpace(single) != "" {
		notices = append(notices, single)
	}
	if len(notices) == 0 {
		return "", "", "", fmt.Errorf("the model must contain a license_notices array")
	}
	for _, rawNotice := range notices {
		trimmed := strings.TrimSpace(rawNotice)
		if trimmed != rawNotice ||
			!licenseNoticePattern.MatchString(trimmed) ||
			dotSegmentPattern.MatchString(trimmed) ||
			strings.Contains(trimmed, ":") {
			return "", "", "", fmt.Errorf("the model license_notices must be normalized paths below licenses/: %q", rawNotice)
		}
	}

	if err := os.MkdirAll(destRoot, 0o755); err != nil {
		return "", "", "", err
	}
	dstPath = filepath.Join(destRoot, modelID+".json")
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	normalized = strings.TrimRight(normalized, "\n") + "\n"
	if err := os.WriteFile(dstPath, []byte(normalized), 0o644); err != nil {
		return "", "", "", err
	}
	return dstPath, modelID, displayName, nil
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
