package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var sbomModules = []string{"qtbase", "qtdeclarative", "qtmultimedia"}

var sbomOptionalModules = []string{"qtwayland"}

var (
	sbomSHA256Pattern   = regexp.MustCompile(`^[0-9A-Fa-f]{64}$`)
	soSuffixPattern     = regexp.MustCompile(`\.so(?:\.\d+)*$`)
	binarySuffixPattern = regexp.MustCompile(`\.(?:dll|dylib)(?:\.\d+)*$`)
	sbomFFmpegPattern   = regexp.MustCompile(`^(?:avcodec|avformat|avutil|swresample|swscale)[-._].+$`)
)

type qtModulePrefix struct {
	prefix string
	module string
}

type qtModuleMarker struct {
	marker string
	module string
}

var qtDLLModules = map[string]string{
	"qtcore":                           "qtbase",
	"qtgui":                            "qtbase",
	"qtnetwork":                        "qtbase",
	"qtopengl":                         "qtbase",
	"qtconcurrent":                     "qtbase",
	"qtwidgets":                        "qtbase",
	"qtprintsupport":                   "qtbase",
	"qtqml":                            "qtdeclarative",
	"qtqmlmeta":                        "qtdeclarative",
	"qtqmlmodels":                      "qtdeclarative",
	"qtqmlworkerscript":                "qtdeclarative",
	"qtquick":                          "qtdeclarative",
	"qtquickcontrols2":                 "qtdeclarative",
	"qtquicktemplates2":                "qtdeclarative",
	"qtmultimedia":                     "qtmultimedia",
	"qtmultimediaquick":                "qtmultimedia",
	"qtsvg":                            "qtsvg",
	"qtdbus":                           "qtbase",
	"qt6dbus":                          "qtbase",
	"qt6xcbqpa":                        "qtbase",
	"qt6waylandclient":                 "qtwayland",
	"qt6waylandeglclienthwintegration": "qtwayland",
	"qt6core":                          "qtbase",
	"qt6gui":                           "qtbase",
	"qt6network":                       "qtbase",
	"qt6opengl":                        "qtbase",
	"qt6concurrent":                    "qtbase",
	"qt6widgets":                       "qtbase",
	"qt6printsupport":                  "qtbase",
	"qt6qml":                           "qtdeclarative",
	"qt6qmlmeta":                       "qtdeclarative",
	"qt6qmlmodels":                     "qtdeclarative",
	"qt6qmlworkerscript":               "qtdeclarative",
	"qt6quick":                         "qtdeclarative",
	"qt6quickcontrols2":                "qtdeclarative",
	"qt6quicktemplates2":               "qtdeclarative",
	"qt6multimedia":                    "qtmultimedia",
	"qt6multimediaquick":               "qtmultimedia",
	"qt6svg":                           "qtsvg",
}

var qtPrefixModules = []qtModulePrefix{
	{"qt6multimedia", "qtmultimedia"},
	{"qtmultimedia", "qtmultimedia"},
	{"qt6svg", "qtsvg"},
	{"qtsvg", "qtsvg"},
	{"qt6qml", "qtdeclarative"},
	{"qtqml", "qtdeclarative"},
	{"qt6quick", "qtdeclarative"},
	{"qtquick", "qtdeclarative"},
	{"qt6labs", "qtdeclarative"},
	{"qtlabs", "qtdeclarative"},
	{"qt6core", "qtbase"},
	{"qtcore", "qtbase"},
	{"qt6gui", "qtbase"},
	{"qtgui", "qtbase"},
	{"qt6network", "qtbase"},
	{"qtnetwork", "qtbase"},
	{"qt6opengl", "qtbase"},
	{"qtopengl", "qtbase"},
	{"qtuiotouch", "qtbase"},
}

var qtPathModules = []qtModuleMarker{
	{"/wayland-graphics-integration-client/", "qtwayland"},
	{"/wayland-decoration-client/", "qtwayland"},
	{"/wayland-shell-integration/", "qtwayland"},
	{"/qml/qtmultimedia/", "qtmultimedia"},
	{"/qml/qtqml/", "qtdeclarative"},
	{"/qml/qtquick/", "qtdeclarative"},
	{"/qml/qt/labs/", "qtdeclarative"},
	{"/multimedia/", "qtmultimedia"},
	{"/imageformats/", "qtbase"},
	{"/platforms/", "qtbase"},
	{"/generic/", "qtbase"},
	{"/networkinformation/", "qtbase"},
	{"/tls/", "qtbase"},
	{"/qml/", "qtdeclarative"},
}

func cmdVerifyQtSBOM(args []string) error {
	fs := flag.NewFlagSet("verify-qt-sbom", flag.ContinueOnError)
	packageRoot := fs.String("package-root", "", "Package directory")
	sbomRoot := fs.String("sbom-root", "", "Directory containing the raw Qt SPDX JSON files from the build audit")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*packageRoot) == "" {
		return errors.New("--package-root is required")
	}
	root, err := filepath.Abs(*packageRoot)
	if err != nil {
		return err
	}
	explicitSBOMRoot := strings.TrimSpace(*sbomRoot) != ""
	sbomDir := ""
	if explicitSBOMRoot {
		if sbomDir, err = filepath.Abs(*sbomRoot); err != nil {
			return err
		}
	} else {
		sbomDir = filepath.Join(root, "licenses", "Qt", "sbom")
	}
	return verifyQtSBOM(root, sbomDir, explicitSBOMRoot)
}

func verifyQtSBOM(root, sbomDir string, explicitSBOMRoot bool) error {
	if !dirExists(sbomDir) {
		hint := ""
		if !explicitSBOMRoot {
			hint = " (pass --sbom-root for an audit directory)"
		}
		return fmt.Errorf("Qt SBOM directory is missing: %s%s", sbomDir, hint)
	}
	files, err := filepath.Glob(filepath.Join(sbomDir, "*.spdx.json"))
	if err != nil {
		return err
	}
	sort.Strings(files)
	type moduleSBOM struct {
		module string
		path   string
	}
	matched := map[string]bool{}
	byModule := make([]moduleSBOM, 0, len(sbomModules)+len(sbomOptionalModules))
	for _, module := range sbomModules {
		matches, err := filepath.Glob(filepath.Join(sbomDir, module+"-*.spdx.json"))
		if err != nil {
			return err
		}
		if len(matches) != 1 {
			return fmt.Errorf("expected one Qt SBOM for %s, found %d", module, len(matches))
		}
		matched[matches[0]] = true
		byModule = append(byModule, moduleSBOM{module: module, path: matches[0]})
	}
	for _, module := range sbomOptionalModules {
		matches, err := filepath.Glob(filepath.Join(sbomDir, module+"-*.spdx.json"))
		if err != nil {
			return err
		}
		if len(matches) > 1 {
			return fmt.Errorf("expected at most one Qt SBOM for %s, found %d", module, len(matches))
		}
		if len(matches) == 1 {
			matched[matches[0]] = true
			byModule = append(byModule, moduleSBOM{module: module, path: matches[0]})
		}
	}
	if len(matched) != len(files) {
		return fmt.Errorf("unexpected Qt SBOM files in %s", sbomDir)
	}
	qtRoot := filepath.Join(root, "licenses", "Qt")
	manifestPath := filepath.Join(qtRoot, "Qt-SBOM-MANIFEST.txt")
	manifestBytes, err := os.ReadFile(manifestPath)
	if err != nil {
		return fmt.Errorf("Qt SBOM manifest is missing: %s", manifestPath)
	}
	manifest := string(manifestBytes)
	gplOnly := map[string]string{}
	for _, sbom := range byModule {
		expected, err := fileSHA256(sbom.path)
		if err != nil {
			return err
		}
		expected = strings.ToUpper(expected)
		name := filepath.Base(sbom.path)
		pattern := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(name) + `\s*$\n\s*SHA-256:\s*([0-9A-Fa-f]+)\s*$`)
		match := pattern.FindStringSubmatch(manifest)
		if match == nil || !sbomSHA256Pattern.MatchString(match[1]) || strings.ToUpper(match[1]) != expected {
			return fmt.Errorf("Qt SBOM hash is missing or incorrect: %s", name)
		}
		data, err := loadSBOMJSON(sbom.path)
		if err != nil {
			return err
		}
		if !strings.HasPrefix(sbomString(data["spdxVersion"]), "SPDX-") {
			return fmt.Errorf("Qt SBOM has no SPDX version: %s", name)
		}
		packages, ok := data["packages"].([]any)
		if !ok || len(packages) == 0 {
			return fmt.Errorf("Qt SBOM has no package list: %s", name)
		}
		collectQtGPLOnlyBinaries(data, gplOnly)
		if !strings.HasPrefix(sbomString(data["name"]), sbom.module+"-") {
			return fmt.Errorf("Qt SBOM document name does not match %s: %s", sbom.module, name)
		}
	}
	var multimedia map[string]any
	for _, sbom := range byModule {
		if sbom.module != "qtmultimedia" {
			continue
		}
		if multimedia, err = loadSBOMJSON(sbom.path); err != nil {
			return err
		}
	}
	multimediaPackages, _ := multimedia["packages"].([]any)
	ffmpegCount := 0
	for _, item := range multimediaPackages {
		if object, ok := item.(map[string]any); ok && object["name"] == "FFmpeg" {
			ffmpegCount++
		}
	}
	if ffmpegCount != 1 {
		return errors.New("qtmultimedia SBOM does not identify exactly one FFmpeg package")
	}
	bundled, err := findSBOMBundledFFmpeg(root)
	if err != nil {
		return err
	}
	if len(bundled) > 0 {
		return fmt.Errorf("FFmpeg files must not be bundled: %s", strings.Join(bundled, ", "))
	}
	linux := fileExists(filepath.Join(root, "lib", "libQt6Core.so.6"))
	if !linux && !fileExists(filepath.Join(qtRoot, "FFmpeg-OPTIONAL.txt")) {
		return errors.New("FFmpeg-OPTIONAL.txt is missing")
	}
	for _, stale := range []string{"FFmpeg-SOURCE-AND-LICENSE.txt", "FFmpeg-SOURCE-OFFER.txt", "LGPL-2.1.txt"} {
		if _, err := os.Stat(filepath.Join(qtRoot, stale)); err == nil {
			return fmt.Errorf("obsolete bundled-FFmpeg license file is present: %s", stale)
		}
	}
	detected, err := detectQtModules(root, gplOnly)
	if err != nil {
		return err
	}
	if len(detected) == 0 {
		return errors.New("no Qt libraries were found in the package")
	}
	known := map[string]bool{}
	for _, sbom := range byModule {
		known[sbom.module] = true
	}
	var missing []string
	for module := range detected {
		if !known[module] {
			missing = append(missing, module)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return fmt.Errorf("Qt libraries have no matching SBOM: %s", strings.Join(missing, ", "))
	}
	fmt.Printf("verified Qt SBOM: %s\n", sbomDir)
	var names []string
	for _, sbom := range byModule {
		names = append(names, sbom.module)
	}
	fmt.Printf("modules: %s; FFmpeg bundled: no\n", strings.Join(names, ", "))
	return nil
}

func loadSBOMJSON(p string) (map[string]any, error) {
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, fmt.Errorf("invalid Qt SBOM JSON: %s: %w", p, err)
	}
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		return nil, fmt.Errorf("invalid Qt SBOM JSON: %s: %w", p, err)
	}
	object, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("Qt SBOM must be an object: %s", p)
	}
	return object, nil
}

func sbomString(value any) string {
	text, _ := value.(string)
	return text
}

func isSBOMFFmpegFile(name string) bool {
	lower := strings.ToLower(name)
	suffix := strings.ToLower(filepath.Ext(lower))
	if suffix != ".dll" && suffix != ".dylib" && !soSuffixPattern.MatchString(lower) {
		return false
	}
	lower = strings.TrimPrefix(lower, "lib")
	return strings.Contains(lower, "ffmpeg") || sbomFFmpegPattern.MatchString(lower)
}

func normalizedBinaryStem(name string) string {
	stem := strings.ToLower(name)
	stem = binarySuffixPattern.ReplaceAllString(stem, "")
	stem = soSuffixPattern.ReplaceAllString(stem, "")
	return strings.TrimPrefix(stem, "lib")
}

func qtModuleForStem(stem string) string {
	if module, ok := qtDLLModules[stem]; ok {
		return module
	}
	for _, entry := range qtPrefixModules {
		if strings.HasPrefix(stem, entry.prefix) {
			return entry.module
		}
	}
	return ""
}

func qtModuleForPath(root, p, stem string) string {
	relative := ""
	if rel, err := filepath.Rel(root, p); err == nil {
		relative = "/" + strings.ToLower(filepath.ToSlash(rel)) + "/"
	}
	if strings.HasPrefix(stem, "qsvg") && (strings.Contains(relative, "/imageformats/") || strings.Contains(relative, "/iconengines/")) {
		return "qtsvg"
	}
	if strings.Contains(relative, "/iconengines/") {
		return "qtbase"
	}
	for _, entry := range qtPathModules {
		if strings.Contains(relative, entry.marker) {
			return entry.module
		}
	}
	return qtModuleForStem(stem)
}

func findSBOMBundledFFmpeg(root string) ([]string, error) {
	var bundled []string
	err := filepath.WalkDir(root, func(p string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !isSBOMFFmpegFile(entry.Name()) {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		bundled = append(bundled, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(bundled)
	return bundled, nil
}

var qtGPLOnly = regexp.MustCompile(`^(?:LicenseRef-Qt-Commercial OR )?GPL-[23]\.0-(?:only|or-later)(?: OR GPL-[23]\.0-(?:only|or-later))*$`)

func collectQtGPLOnlyBinaries(doc map[string]any, byStem map[string]string) {
	restricted := map[string]string{}
	packages, _ := doc["packages"].([]any)
	for _, raw := range packages {
		pkg, _ := raw.(map[string]any)
		id := sbomString(pkg["SPDXID"])
		terms := sbomString(pkg["licenseConcluded"])
		if id != "" && qtGPLOnly.MatchString(terms) {
			restricted[id] = terms
		}
	}
	if len(restricted) == 0 {
		return
	}
	files := map[string]string{}
	relations, _ := doc["relationships"].([]any)
	for _, raw := range relations {
		rel, _ := raw.(map[string]any)
		terms := restricted[sbomString(rel["spdxElementId"])]
		if terms != "" && sbomString(rel["relationshipType"]) == "CONTAINS" {
			files[sbomString(rel["relatedSpdxElement"])] = terms
		}
	}
	entries, _ := doc["files"].([]any)
	for _, raw := range entries {
		file, _ := raw.(map[string]any)
		terms := files[sbomString(file["SPDXID"])]
		name := sbomString(file["fileName"])
		base := filepath.Base(name)
		if terms != "" && (isQtBinaryFile(base) || isQtFrameworkBinary(".", name)) {
			byStem[normalizedBinaryStem(base)] = terms
		}
	}
}

func detectQtModules(root string, gplOnly map[string]string) (map[string]bool, error) {
	detected := map[string]bool{}
	err := filepath.WalkDir(root, func(p string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		if !isQtBinaryFile(entry.Name()) && !isQtFrameworkBinary(root, p) {
			return nil
		}
		stem := normalizedBinaryStem(entry.Name())
		if terms, found := gplOnly[stem]; found {
			return fmt.Errorf("Qt binary has only GPL open-source options: %s (%s)", p, terms)
		}
		module := qtModuleForPath(root, p, stem)
		if module == "" {
			if strings.HasPrefix(stem, "qt") {
				return fmt.Errorf("Qt library has no matching SBOM module: %s", entry.Name())
			}
			return nil
		}
		detected[module] = true
		return nil
	})
	if err != nil {
		return nil, err
	}
	return detected, nil
}

func isQtBinaryFile(name string) bool {
	lower := strings.ToLower(name)
	return binarySuffixPattern.MatchString(lower) || soSuffixPattern.MatchString(lower)
}

func isQtFrameworkBinary(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	if err != nil {
		return false
	}
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		if strings.EqualFold(part, filepath.Base(p)+".framework") {
			return true
		}
	}
	return false
}
