package main

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/yh2237/UtauTTS/cmd/tools/internal/toolutil"
)

type plannedGoLicense struct {
	name string
	data []byte
}

func cmdCollectGoLicenses(root string, args []string) error {
	fs := flag.NewFlagSet("collect-go-licenses", flag.ContinueOnError)
	packageDir := fs.String("package-dir", "", "Package directory")
	repoRoot := fs.String("root", root, "Repository root")
	goCommand := fs.String("go", "go", "Go command")
	modulesPath := fs.String("modules", "", "Module list path (default tools/go-license-modules.txt)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*packageDir) == "" {
		return fmt.Errorf("--package-dir is required")
	}
	return collectGoLicenses(*repoRoot, *goCommand, nil, *packageDir, *modulesPath)
}

func cmdVerifyGoLicenses(root string, args []string) error {
	fs := flag.NewFlagSet("verify-go-licenses", flag.ContinueOnError)
	packageDir := fs.String("package-dir", "", "Package directory")
	repoRoot := fs.String("root", root, "Repository root")
	goCommand := fs.String("go", "go", "Go command")
	modulesPath := fs.String("modules", "", "Module list path (default tools/go-license-modules.txt)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*packageDir) == "" {
		return fmt.Errorf("--package-dir is required")
	}
	return verifyGoLicenses(*repoRoot, *goCommand, nil, *packageDir, *modulesPath)
}

func collectGoLicenses(root, goCmd string, env []string, packageDir, modulesPath string) error {
	planned, err := planGoLicenses(root, goCmd, env, modulesPath)
	if err != nil {
		return err
	}
	licenseDir := filepath.Join(packageDir, "licenses", "Go")
	if err := os.MkdirAll(licenseDir, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(licenseDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			if err := os.Remove(filepath.Join(licenseDir, entry.Name())); err != nil {
				return err
			}
		}
	}
	for _, item := range planned {
		if err := os.WriteFile(filepath.Join(licenseDir, item.name), item.data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func verifyGoLicenses(root, goCmd string, env []string, packageDir, modulesPath string) error {
	planned, err := planGoLicenses(root, goCmd, env, modulesPath)
	if err != nil {
		return err
	}
	licenseDir := filepath.Join(packageDir, "licenses", "Go")
	entries, err := os.ReadDir(licenseDir)
	if err != nil {
		return fmt.Errorf("licenses/Go directory is missing or unreadable: %w", err)
	}
	expected := make(map[string]bool, len(planned))
	for _, item := range planned {
		expected[item.name] = true
		p := filepath.Join(licenseDir, item.name)
		if !fileExists(p) {
			return fmt.Errorf("required Go license file is missing: %s", p)
		}
	}
	var unexpected []string
	for _, entry := range entries {
		if entry.IsDir() {
			unexpected = append(unexpected, entry.Name()+"/")
			continue
		}
		if !expected[entry.Name()] {
			unexpected = append(unexpected, entry.Name())
		}
	}
	if len(unexpected) > 0 {
		sort.Strings(unexpected)
		return fmt.Errorf("unexpected or obsolete files in %s: %s", licenseDir, strings.Join(unexpected, ", "))
	}
	return nil
}

func planGoLicenses(root, goCmd string, env []string, modulesPath string) ([]plannedGoLicense, error) {
	if modulesPath == "" {
		modulesPath = filepath.Join(root, "tools", "go-license-modules.txt")
	}
	modules, err := readNonEmptyLines(modulesPath)
	if err != nil {
		return nil, err
	}
	return goLicensesForModules(root, goCmd, env, modules, true)
}

func goLicensesForModules(root, goCmd string, env, modules []string, deduplicate bool) ([]plannedGoLicense, error) {
	goRoot, err := goCmdOutput(goCmd, root, env, "env", "GOROOT")
	if err != nil {
		return nil, fmt.Errorf("go env GOROOT: %w", err)
	}

	readRequired := func(src string) ([]byte, error) {
		data, err := os.ReadFile(src)
		if err != nil {
			return nil, fmt.Errorf("required Go license file was not found: %s", src)
		}
		return data, nil
	}

	goLicenseData, err := readRequired(filepath.Join(goRoot, "LICENSE"))
	if err != nil {
		return nil, err
	}
	cmudictData, err := readRequired(filepath.Join(root, "licenses", "Go", "CMUDICT-LICENSE.txt"))
	if err != nil {
		return nil, err
	}
	pinyinData, err := readRequired(filepath.Join(root, "licenses", "Go", "PINYIN-DATA-NOTICE.txt"))
	if err != nil {
		return nil, err
	}

	planned := []plannedGoLicense{
		{name: "GO-LICENSE.txt", data: goLicenseData},
		{name: "CMUDICT-LICENSE.txt", data: cmudictData},
		{name: "PINYIN-DATA-NOTICE.txt", data: pinyinData},
	}

	primaryHashes := map[string]bool{
		normalizedContentHash(goLicenseData): true,
	}
	if worldData, err := os.ReadFile(filepath.Join(root, "third_party", "world", "LICENSE.txt")); err == nil {
		primaryHashes[normalizedContentHash(worldData)] = true
	}

	moduleNameReplacer := strings.NewReplacer("/", "_", ".", "_")
	pathReplacer := strings.NewReplacer("/", "__", "\\", "__")

	for _, module := range modules {
		info, err := goCmdOutput(goCmd, root, env, "list", "-m", "-f", "{{.Dir}}|{{.Version}}", module)
		if err != nil {
			return nil, fmt.Errorf("go list -m %s: %w", module, err)
		}
		moduleDir, moduleVersion, found := strings.Cut(info, "|")
		// Modules only compiled on another OS (e.g. purego on Linux) may not be cached yet.
		if found && moduleDir == "" && moduleVersion != "" {
			if _, err := goCmdOutput(goCmd, root, env, "mod", "download", module); err != nil {
				return nil, fmt.Errorf("go mod download %s: %w", module, err)
			}
			if info, err = goCmdOutput(goCmd, root, env, "list", "-m", "-f", "{{.Dir}}|{{.Version}}", module); err != nil {
				return nil, fmt.Errorf("go list -m %s: %w", module, err)
			}
			moduleDir, moduleVersion, found = strings.Cut(info, "|")
		}
		if !found || moduleDir == "" || moduleVersion == "" {
			return nil, fmt.Errorf("could not resolve Go module metadata: %s", info)
		}
		safeName := moduleNameReplacer.Replace(module)

		var sources []string
		err = filepath.WalkDir(moduleDir, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() || goLicenseFileKind(entry.Name()) == "" {
				return nil
			}
			sources = append(sources, path)
			return nil
		})
		if err != nil {
			return nil, err
		}
		sort.Strings(sources)

		licenseCount := 0
		for _, source := range sources {
			primary := goLicenseFileKind(filepath.Base(source)) == "primary"
			relative, err := filepath.Rel(moduleDir, source)
			if err != nil {
				return nil, err
			}
			destinationName := pathReplacer.Replace(relative)
			switch relative {
			case "LICENSE":
				destinationName = "LICENSE.txt"
			case "NOTICE":
				destinationName = "NOTICE.txt"
			case "PATENTS":
				destinationName = "PATENTS.txt"
			}
			data, err := os.ReadFile(source)
			if err != nil {
				return nil, err
			}
			outName := safeName + "-" + moduleVersion + "-" + destinationName
			if primary {
				licenseCount++
				sum := normalizedContentHash(data)
				if deduplicate && primaryHashes[sum] {
					continue
				}
				primaryHashes[sum] = true
			}
			planned = append(planned, plannedGoLicense{name: outName, data: data})
		}
		if licenseCount == 0 {
			return nil, fmt.Errorf("license file was not found for Go module: %s", module)
		}
	}
	return planned, nil
}

func goLicenseFileKind(name string) string {
	upper := strings.ToUpper(name)
	switch {
	case upper == "LICENSE" || strings.HasPrefix(upper, "LICENSE."):
		return "primary"
	case upper == "COPYING" || strings.HasPrefix(upper, "COPYING."):
		return "primary"
	case strings.HasPrefix(upper, "THIRD_PARTY_NOTICES"), strings.HasPrefix(upper, "DATA_LICENSES"):
		return "other"
	case upper == "PATENTS" || strings.HasPrefix(upper, "PATENTS."):
		return "other"
	case upper == "NOTICE" || strings.HasPrefix(upper, "NOTICE."):
		return "other"
	}
	return ""
}

func goCmdOutput(command, dir string, env []string, args ...string) (string, error) {
	return toolutil.Output(dir, env, command, args...)
}

func readNonEmptyLines(p string) ([]string, error) {
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var lines []string
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines, nil
}

func normalizedContentHash(data []byte) string {
	normalized := strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n"))
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:])
}
