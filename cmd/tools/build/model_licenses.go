package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/yh2237/UtauTTS/cmd/tools/internal/toolutil"
)

var (
	errNoticeEmpty   = errors.New("license_notices entries must be nonempty strings")
	errNoticeInvalid = errors.New("license_notices entries must be normalized paths below licenses/")
)

func cmdModelLicenses(root string, args []string) error {
	fs := flag.NewFlagSet("model-licenses", flag.ContinueOnError)
	models := fs.String("models", "", "Models directory")
	packageRoot := fs.String("package-root", "", "Package directory")
	repositoryRoot := fs.String("repository-root", root, "Repository root")
	checkOnly := fs.Bool("check-only", false, "Only verify that packaged notices exist")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*models) == "" {
		return errors.New("--models is required")
	}
	if strings.TrimSpace(*packageRoot) == "" {
		return errors.New("--package-root is required")
	}
	modelsRoot, err := filepath.Abs(*models)
	if err != nil {
		return err
	}
	pkgRoot, err := filepath.Abs(*packageRoot)
	if err != nil {
		return err
	}
	repoRoot := ""
	if !*checkOnly {
		if strings.TrimSpace(*repositoryRoot) == "" {
			return errors.New("--repository-root is required unless --check-only is used")
		}
		if repoRoot, err = filepath.Abs(*repositoryRoot); err != nil {
			return err
		}
	}
	return copyModelNotices(modelsRoot, pkgRoot, repoRoot, *checkOnly)
}

func copyModelNotices(modelsRoot, packageRoot, repositoryRoot string, checkOnly bool) error {
	models, err := loadModelNotices(modelsRoot)
	if err != nil {
		return err
	}
	if checkOnly {
		for _, model := range models {
			for _, relative := range model.LicenseNotices {
				destination := filepath.Join(packageRoot, filepath.FromSlash(relative))
				if !fileExists(destination) {
					return fmt.Errorf("%s: packaged license notice is missing: %s", model.Name, relative)
				}
			}
		}
		return nil
	}
	licensesRoot, err := filepath.EvalSymlinks(filepath.Join(repositoryRoot, "licenses"))
	if err != nil {
		return fmt.Errorf("licenses directory was not found: %s", filepath.Join(repositoryRoot, "licenses"))
	}
	copied := map[string]bool{}
	var printed []string
	for _, model := range models {
		for _, relative := range model.LicenseNotices {
			source := filepath.Join(repositoryRoot, filepath.FromSlash(relative))
			resolved, err := filepath.EvalSymlinks(source)
			if err != nil {
				return fmt.Errorf("%s: license notice was not found: %s", model.Name, relative)
			}
			inside, err := filepath.Rel(licensesRoot, resolved)
			if err != nil || inside == ".." || strings.HasPrefix(inside, ".."+string(filepath.Separator)) {
				return fmt.Errorf("%s: license notice escapes licenses/: %s", model.Name, relative)
			}
			if !fileExists(resolved) {
				return fmt.Errorf("%s: license notice was not found: %s", model.Name, relative)
			}
			destination := filepath.Join(packageRoot, filepath.FromSlash(relative))
			if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
				return err
			}
			if err := copyFilePreservingMetadata(resolved, destination); err != nil {
				return err
			}
			if !copied[relative] {
				copied[relative] = true
				printed = append(printed, relative)
			}
		}
	}
	sort.Strings(printed)
	for _, relative := range printed {
		fmt.Printf("model license notice: %s\n", relative)
	}
	return nil
}

// loadModelNoticesは、モデルファイルとフォルダごとのnotices.jsonから、ライセンスの項目を読む。
func loadModelNotices(modelsRoot string) ([]modelFile, error) {
	paths, err := listModelFiles(modelsRoot)
	if err != nil {
		return nil, err
	}
	folders, err := filepath.Glob(filepath.Join(modelsRoot, "*", "notices.json"))
	if err != nil {
		return nil, err
	}
	var models []modelFile
	for _, modelPath := range append(paths, folders...) {
		model, err := readModelFile(modelPath)
		if err == nil {
			err = model.validateLicense()
		}
		name, _ := filepath.Rel(modelsRoot, modelPath)
		model.Name = filepath.ToSlash(name)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", model.Name, err)
		}
		models = append(models, model)
	}
	return models, nil
}

func (m modelFile) validateLicense() error {
	if strings.TrimSpace(m.License) == "" {
		return errors.New("license is required")
	}
	if len(m.LicenseNotices) == 0 {
		return errors.New("license_notices is required")
	}
	for _, notice := range m.LicenseNotices {
		if err := validateNoticePath(notice); err != nil {
			return err
		}
	}
	return nil
}

func validateNoticePath(value string) error {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return errNoticeEmpty
	}
	if trimmed != value || strings.HasPrefix(value, "/") || value != path.Clean(value) {
		return errNoticeInvalid
	}
	parts := strings.Split(value, "/")
	if len(parts) < 2 || parts[0] != "licenses" {
		return errNoticeInvalid
	}
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || strings.ContainsAny(part, `\:`) {
			return errNoticeInvalid
		}
	}
	return nil
}

func copyFilePreservingMetadata(source, destination string) error {
	info, err := os.Stat(source)
	if err != nil {
		return err
	}
	if err := toolutil.CopyFile(source, destination); err != nil {
		return err
	}
	return os.Chtimes(destination, info.ModTime(), info.ModTime())
}
