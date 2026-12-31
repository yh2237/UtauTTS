package main

import (
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var (
	qtVersionMajorRe  = regexp.MustCompile(`QT_VERSION_MAJOR\s+([0-9]+)`)
	qtVersionMinorRe  = regexp.MustCompile(`QT_VERSION_MINOR\s+([0-9]+)`)
	qtVersionPatchRe  = regexp.MustCompile(`QT_VERSION_PATCH\s+([0-9]+)`)
	ffmpegFilePattern = regexp.MustCompile(`(?i)^(lib)?(avcodec|avformat|avutil|swresample|swscale)[-_.].*|ffmpeg`)
)

type qtLicenseOptions struct {
	Root        string
	PackageRoot string
	Platform    string
	QtRoot      string
	ScanRoots   []string
	AuditDir    string
}

func cmdLicenses(root string, args []string) error {
	fs := flag.NewFlagSet("licenses", flag.ContinueOnError)
	packageRoot := fs.String("package-root", "", "Package root directory")
	variant := fs.String("variant", "windows-gui", "Target variant: windows-gui, windows-server, linux, linux-gui, macos-gui, macos-server")
	qtRoot := fs.String("qt-root", "", "Qt SDK root directory (required for macos-gui and linux-gui, auto-detected for windows-gui)")
	appPath := fs.String("app-path", "", "Path to scan for bundled FFmpeg files (defaults to app/ on Windows, UtauTTS.app on macOS, lib/, plugins/, and qml/ on Linux)")
	auditDir := fs.String("audit-dir", "", "Directory to store raw Qt SPDX SBOM files")
	goCmd := fs.String("go", "go", "Go executable path")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*packageRoot) == "" {
		return fmt.Errorf("-package-root is required")
	}
	absPkg, err := filepath.Abs(*packageRoot)
	if err != nil {
		return err
	}
	switch *variant {
	case "windows-gui":
		if err := stageCommonLicenses(root, *goCmd, nil, absPkg); err != nil {
			return err
		}
		scan := *appPath
		if scan == "" {
			scan = filepath.Join(absPkg, "app")
		}
		if err := collectQtLicenses(qtLicenseOptions{
			Root:        root,
			PackageRoot: absPkg,
			Platform:    "windows",
			QtRoot:      *qtRoot,
			ScanRoots:   []string{scan},
			AuditDir:    *auditDir,
		}); err != nil {
			return err
		}
	case "linux-gui":
		if err := stageCommonLicenses(root, *goCmd, nil, absPkg); err != nil {
			return err
		}
		scans := linuxQtScanRoots(absPkg)
		if *appPath != "" {
			scans = []string{*appPath}
		}
		if err := collectQtLicenses(qtLicenseOptions{
			Root:        root,
			PackageRoot: absPkg,
			Platform:    "linux",
			QtRoot:      *qtRoot,
			ScanRoots:   scans,
			AuditDir:    *auditDir,
		}); err != nil {
			return err
		}
	case "macos-gui":
		if err := stageCommonLicenses(root, *goCmd, nil, absPkg); err != nil {
			return err
		}
		scan := *appPath
		if scan == "" {
			scan = filepath.Join(absPkg, "UtauTTS.app")
		}
		if err := collectQtLicenses(qtLicenseOptions{
			Root:        root,
			PackageRoot: absPkg,
			Platform:    "macos",
			QtRoot:      *qtRoot,
			ScanRoots:   []string{scan},
			AuditDir:    *auditDir,
		}); err != nil {
			return err
		}
	case "windows-server", "linux", "macos-server":
		if err := stageCommonLicenses(root, *goCmd, nil, absPkg); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unknown variant %q (expected windows-gui, windows-server, linux, linux-gui, macos-gui, or macos-server)", *variant)
	}
	fmt.Printf("Collected third-party licenses for %s at %s\n", *variant, filepath.Join(absPkg, "licenses"))
	return nil
}

func stageCommonLicenses(root, goCmd string, env []string, packageDir string) error {
	licenseRoot := filepath.Join(packageDir, "licenses")
	if err := os.MkdirAll(licenseRoot, 0o755); err != nil {
		return err
	}
	if err := collectGoLicenses(root, goCmd, env, packageDir, ""); err != nil {
		return err
	}

	openJTalkSrc := filepath.Join(root, "licenses", "openjtalk")
	if !dirExists(openJTalkSrc) {
		return fmt.Errorf("Open JTalk license sources are missing: %s", openJTalkSrc)
	}
	// Remove any stale lowercase licenses/openjtalk before creating licenses/OpenJTalk
	// so case-sensitive and case-insensitive filesystems both end up with canonical casing.
	_ = os.RemoveAll(filepath.Join(licenseRoot, "openjtalk"))
	openJTalkDst := filepath.Join(licenseRoot, "OpenJTalk")
	if err := os.MkdirAll(openJTalkDst, 0o755); err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(openJTalkDst, "DICTIONARY_COPYING.txt"))

	entries, err := os.ReadDir(openJTalkSrc)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if err := copyFile(filepath.Join(openJTalkSrc, entry.Name()), filepath.Join(openJTalkDst, entry.Name())); err != nil {
			return err
		}
	}
	dictCopying := filepath.Join(packageDir, "runtime", openJTalkDictName, "COPYING")
	if !fileExists(dictCopying) {
		return fmt.Errorf("Open JTalk dictionary license was not found: %s", dictCopying)
	}

	worldDst := filepath.Join(licenseRoot, "WORLD")
	copies := [][2]string{
		{filepath.Join(root, "licenses", "UNICODE.txt"), filepath.Join(licenseRoot, "UNICODE.txt")},
		{filepath.Join(root, "third_party", "world", "LICENSE.txt"), filepath.Join(worldDst, "WORLD-LICENSE.txt")},
		{filepath.Join(root, "third_party", "world", "OOURA-NOTICE.txt"), filepath.Join(worldDst, "OOURA-NOTICE.txt")},
		{filepath.Join(root, "third_party", "world", "MACRODEFINITIONS-LICENSE.txt"), filepath.Join(worldDst, "MACRODEFINITIONS-LICENSE.txt")},
		{filepath.Join(root, "licenses", "MATERIAL-SYMBOLS.txt"), filepath.Join(licenseRoot, "MATERIAL-SYMBOLS.txt")},
		{filepath.Join(root, "licenses", "LINE-SEED-JP.txt"), filepath.Join(licenseRoot, "LINE-SEED-JP.txt")},
		{filepath.Join(root, "licenses", "APACHE-2.0.txt"), filepath.Join(licenseRoot, "APACHE-2.0.txt")},
		{filepath.Join(root, "licenses", "G2P-EN-NOTICE.txt"), filepath.Join(licenseRoot, "G2P-EN-NOTICE.txt")},
		{filepath.Join(root, "licenses", "MISAKI-LEXICON-NOTICE.txt"), filepath.Join(licenseRoot, "MISAKI-LEXICON-NOTICE.txt")},
		{filepath.Join(root, "licenses", "CHINESE-LEXICON-NOTICE.txt"), filepath.Join(licenseRoot, "CHINESE-LEXICON-NOTICE.txt")},
	}
	for _, pair := range copies {
		if !fileExists(pair[0]) {
			return fmt.Errorf("required license file was not found: %s", pair[0])
		}
		if err := copyFile(pair[0], pair[1]); err != nil {
			return err
		}
	}
	return nil
}

func findQtConfigCmake(qtRoot string) (string, error) {
	direct := filepath.Join(qtRoot, "lib", "cmake", "Qt6", "Qt6Config.cmake")
	if fileExists(direct) {
		return direct, nil
	}
	var found string
	err := filepath.WalkDir(qtRoot, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return nil
		}
		if strings.HasSuffix(filepath.ToSlash(p), "/lib/cmake/Qt6/Qt6Config.cmake") {
			found = p
			return fs.SkipAll
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if found == "" {
		return "", fmt.Errorf("Qt6Config.cmake was not found below %s", qtRoot)
	}
	return found, nil
}

func parseQtVersionFromConfig(configPath string) (major, minor, patch string, err error) {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return "", "", "", err
	}
	text := string(data)
	m1 := qtVersionMajorRe.FindStringSubmatch(text)
	m2 := qtVersionMinorRe.FindStringSubmatch(text)
	m3 := qtVersionPatchRe.FindStringSubmatch(text)
	if m1 == nil || m2 == nil || m3 == nil {
		return "", "", "", fmt.Errorf("Qt version could not be read from %s", configPath)
	}
	return m1[1], m2[1], m3[1], nil
}

func findBundledFFmpegFiles(scanRoot string) ([]string, error) {
	if !dirExists(scanRoot) {
		return nil, nil
	}
	var matches []string
	err := filepath.WalkDir(scanRoot, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		if ffmpegFilePattern.MatchString(d.Name()) {
			matches = append(matches, p)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(matches)
	return matches, nil
}

func findQtLGPLText(searchRoots ...string) string {
	for _, root := range searchRoots {
		if !dirExists(root) {
			continue
		}
		var found string
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			lower := strings.ToLower(d.Name())
			if lower == "lgplv3.txt" || lower == "lgpl-3.0.txt" {
				found = p
				return fs.SkipAll
			}
			return nil
		})
		if found != "" {
			return found
		}
	}
	return ""
}

func collectQtLicenses(opts qtLicenseOptions) error {
	if opts.Platform != "windows" && opts.Platform != "macos" && opts.Platform != "linux" {
		return fmt.Errorf("unsupported Qt license platform %q", opts.Platform)
	}
	qtRoot := opts.QtRoot
	if qtRoot == "" {
		if opts.Platform == "windows" {
			var err error
			qtRoot, err = resolveWindowsQtRoot(opts.Root, "")
			if err != nil {
				return fmt.Errorf("Qt license collection requires the Qt kit used for the GUI build: %w", err)
			}
		} else {
			return fmt.Errorf("qt-root is required for %s Qt license collection", opts.Platform)
		}
	}
	absQtRoot, err := filepath.Abs(qtRoot)
	if err != nil {
		return err
	}
	qtConfigPath, err := findQtConfigCmake(absQtRoot)
	if err != nil {
		return err
	}
	qtMajor, qtMinor, qtPatch, err := parseQtVersionFromConfig(qtConfigPath)
	if err != nil {
		return err
	}
	qtVersion := fmt.Sprintf("%s.%s.%s", qtMajor, qtMinor, qtPatch)
	qtDocSeries := fmt.Sprintf("%s.%s", qtMajor, qtMinor)
	qtSdkParent := filepath.Clean(filepath.Join(absQtRoot, "..", ".."))
	toolsRoot := filepath.Join(qtSdkParent, "Tools")

	licenseRoot := filepath.Join(opts.PackageRoot, "licenses")
	qtLicenseRoot := filepath.Join(licenseRoot, "Qt")
	if err := os.MkdirAll(qtLicenseRoot, 0o755); err != nil {
		return err
	}
	for _, stale := range []string{"LGPL-2.1.txt", "FFmpeg-SOURCE-AND-LICENSE.txt", "FFmpeg-SOURCE-OFFER.txt", "FFmpeg-OPTIONAL.txt"} {
		_ = os.Remove(filepath.Join(qtLicenseRoot, stale))
	}
	_ = os.RemoveAll(filepath.Join(qtLicenseRoot, "sbom"))

	var sbomSourceRoot string
	for _, candidate := range []string{filepath.Join(absQtRoot, "sbom"), filepath.Join(qtSdkParent, "sbom")} {
		if dirExists(candidate) {
			sbomSourceRoot = candidate
			break
		}
	}
	if sbomSourceRoot == "" {
		return fmt.Errorf("Qt SBOM directory was not found below %s", absQtRoot)
	}

	auditDir := opts.AuditDir
	if auditDir == "" {
		auditDir = filepath.Join(opts.Root, "build", "license-audit", "Qt", opts.Platform)
	}
	auditDir, err = filepath.Abs(auditDir)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(auditDir); err != nil {
		return err
	}
	if err := os.MkdirAll(auditDir, 0o755); err != nil {
		return err
	}

	sbomNames := []string{
		fmt.Sprintf("qtbase-%s.spdx.json", qtVersion),
		fmt.Sprintf("qtdeclarative-%s.spdx.json", qtVersion),
		fmt.Sprintf("qtmultimedia-%s.spdx.json", qtVersion),
	}
	if opts.Platform == "linux" {
		sbomNames = append(sbomNames, fmt.Sprintf("qtwayland-%s.spdx.json", qtVersion))
	}
	var manifest strings.Builder
	fmt.Fprintf(&manifest, "Qt SBOM files for Qt %s\n", qtVersion)
	manifest.WriteString("=================================\n\n")
	manifest.WriteString("Raw SPDX JSON files are kept in the build audit directory and are not included in the release package.\n")
	fmt.Fprintf(&manifest, "Audit directory: build/license-audit/Qt/%s\n\n", opts.Platform)
	for _, sbomName := range sbomNames {
		sbomSrc := filepath.Join(sbomSourceRoot, sbomName)
		if !fileExists(sbomSrc) {
			return fmt.Errorf("Qt SBOM file was not found: %s", sbomSrc)
		}
		if err := copyFile(sbomSrc, filepath.Join(auditDir, sbomName)); err != nil {
			return err
		}
		hash, err := fileSHA256(sbomSrc)
		if err != nil {
			return err
		}
		fmt.Fprintf(&manifest, "%s\n  SHA-256: %s\n", sbomName, strings.ToUpper(hash))
	}

	scanRoots := opts.ScanRoots
	if len(scanRoots) == 0 {
		switch opts.Platform {
		case "windows":
			scanRoots = []string{filepath.Join(opts.PackageRoot, "app")}
		case "macos":
			scanRoots = []string{filepath.Join(opts.PackageRoot, "UtauTTS.app")}
		case "linux":
			scanRoots = linuxQtScanRoots(opts.PackageRoot)
		}
	}
	var ffmpegFiles []string
	for _, scanRoot := range scanRoots {
		found, err := findBundledFFmpegFiles(scanRoot)
		if err != nil {
			return err
		}
		ffmpegFiles = append(ffmpegFiles, found...)
	}
	if len(ffmpegFiles) > 0 {
		return fmt.Errorf("FFmpeg files must not be bundled: %s", strings.Join(ffmpegFiles, ", "))
	}
	manifest.WriteString("\nQt Multimedia FFmpeg status:\n")
	manifest.WriteString("FFmpeg is not bundled. The Qt Multimedia SBOM may list optional FFmpeg support from the Qt SDK.\n")
	manifest.WriteString("FFmpeg package files bundled: false\n")
	if err := os.WriteFile(filepath.Join(qtLicenseRoot, "Qt-SBOM-MANIFEST.txt"), []byte(manifest.String()), 0o644); err != nil {
		return err
	}

	lgplSrc := findQtLGPLText(absQtRoot, toolsRoot)
	if lgplSrc == "" {
		lgplSrc = filepath.Join(opts.Root, "licenses", "Qt", "LGPL-3.0.txt")
	}
	if !fileExists(lgplSrc) {
		return fmt.Errorf("required Qt license file was not found: %s", lgplSrc)
	}
	if err := copyFile(lgplSrc, filepath.Join(qtLicenseRoot, "LGPL-3.0.txt")); err != nil {
		return err
	}
	gplSrc := filepath.Join(opts.Root, "licenses", "Qt", "GPL-3.0.txt")
	if !fileExists(gplSrc) {
		return fmt.Errorf("required Qt license file was not found: %s", gplSrc)
	}
	if err := copyFile(gplSrc, filepath.Join(qtLicenseRoot, "GPL-3.0.txt")); err != nil {
		return err
	}

	var deployedModules string
	switch opts.Platform {
	case "linux":
		deployedModules = "The deployed modules are the libQt6 libraries in lib/ and the plugins and QML\nmodules in plugins/ and qml/."
	case "windows":
		deployedModules = "The deployed modules are the Qt6 DLLs, plugins, and QML modules in app/."
	default:
		deployedModules = "The deployed modules are the Qt frameworks, plugins, and QML modules in\nUtauTTS.app/Contents."
	}
	sourceOffer := fmt.Sprintf(`Qt source offer
===============

This package contains dynamically linked Qt %s libraries.
This is a written offer for the complete corresponding source of the LGPL-covered
Qt modules used by this package. For at least three years after this package was
distributed, UtauTTS will provide that source in a machine-readable archive at no
charge other than the reasonable cost of performing the source distribution.

Source requests:
https://github.com/yh2237/UtauTTS/issues/new?title=Qt%%20source%%20request

Include the UtauTTS release version and Qt version %s in a request.
Identify the Qt modules concerned. The repository and its build scripts provide
the corresponding application source and relinking information.

Qt source locations:
Download the source archives for qtbase, qtdeclarative and qtmultimedia
(and qtwayland on Linux) free of charge from:
https://download.qt.io/archive/qt/%s/%s/submodules/
https://code.qt.io/cgit/qt/qt5.git/tag/?h=v%s

%s This offer covers the exact Qt
version used by this package, not an arbitrary later version.
`, qtVersion, qtVersion, qtDocSeries, qtVersion, qtVersion, deployedModules)
	if err := os.WriteFile(filepath.Join(qtLicenseRoot, "Qt-SOURCE-OFFER.txt"), []byte(sourceOffer), 0o644); err != nil {
		return err
	}

	var relink string
	switch opts.Platform {
	case "linux":
		relink = `Qt replacement and relinking information
==========================================

The GUI links dynamically to the Qt shared libraries distributed under lib/,
with Qt plugins under plugins/ and Qt QML modules under qml/. An end user may
replace those files with compatible modified LGPL-covered Qt builds, subject to
Qt's license terms and ABI compatibility. The GUI and the plugins find lib/
through RUNPATH entries relative to their own location.

To rebuild the application against a modified Qt build:

1. Obtain the UtauTTS source for the same release.
2. Set QT_ROOT to a Qt kit containing lib/cmake/Qt6/Qt6Config.cmake.
3. Run ` + "`go run ./cmd/tools/build linux`" + ` as described in docs/building.md.
4. Replace the files under lib/, plugins/, and qml/ in the resulting package
   with compatible modified Qt files.

The corresponding Qt source offer, LGPLv3 and GPLv3 texts, and third-party attribution
information are included beside this file. Raw Qt SBOM JSON files are kept in
build/license-audit/Qt/linux during the build.
`
	case "windows":
		relink = `Qt replacement and relinking information
==========================================

The GUI links dynamically to the Qt DLLs distributed under app/. An end user may
replace those DLLs with compatible modified LGPL-covered Qt builds, subject to
Qt's license terms and ABI compatibility.

To rebuild the application against a modified Qt build:

1. Obtain the UtauTTS source for the same release.
2. Set QT_ROOT to the Qt compiler kit directory containing lib/cmake/Qt6.
3. Run ` + "`go run ./cmd/tools/build win`" + ` as described in docs/building.md.
4. Deploy the resulting application with the compatible modified Qt DLLs.

The corresponding Qt source offer, LGPLv3 and GPLv3 texts, and third-party attribution
information are included beside this file. Raw Qt SBOM JSON files are kept in
build/license-audit/Qt/windows during the build.
`
	default:
		relink = `Qt replacement and relinking information
==========================================

The GUI links dynamically to the Qt frameworks distributed inside
UtauTTS.app/Contents/Frameworks. An end user may replace those frameworks with
compatible modified LGPL-covered Qt builds, subject to Qt's license terms and
ABI compatibility.

To rebuild the application against a modified Qt build:

1. Obtain the UtauTTS source for the same release.
2. Set QT_ROOT to a Qt kit containing lib/cmake/Qt6/Qt6Config.cmake.
3. Set MACOS_ARCH=arm64 and run ` + "`go run ./cmd/tools/build macos`" + ` on an Apple Silicon Mac.
4. Replace the frameworks inside the resulting app bundle with compatible
   modified Qt frameworks and verify their install names and rpaths.

The corresponding Qt source offer, LGPLv3 and GPLv3 texts, and third-party attribution
information are included beside this file. The source request procedure is in
Qt-SOURCE-OFFER.txt.
`
	}
	if err := os.WriteFile(filepath.Join(qtLicenseRoot, "Qt-RELINK-INSTRUCTIONS.txt"), []byte(relink), 0o644); err != nil {
		return err
	}

	attributions := fmt.Sprintf(`Qt %s third-party attributions
======================================

Qt modules contain third-party components with their own copyright and
license terms. Raw SPDX SBOM files used for this package are kept in the build
audit directory, with SHA-256 values recorded in Qt-SBOM-MANIFEST.txt. The
version-specific reference list for this Qt version is:
https://doc.qt.io/qt-%s/licenses-used-in-qt.html

Qt Multimedia attribution and optional FFmpeg guidance:
https://doc.qt.io/qt-%s/qtmultimedia-attribution-ffmpeg.html
https://ffmpeg.org/legal.html

The LGPLv3 and GPLv3 texts are included beside this file.
`, qtVersion, qtDocSeries, qtDocSeries)
	terms, err := os.ReadFile(filepath.Join(opts.Root, "licenses", "Qt", "THIRD-PARTY.txt"))
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(qtLicenseRoot, "Qt-THIRD-PARTY-ATTRIBUTIONS.txt"), append([]byte(attributions+"\n"), terms...), 0o644); err != nil {
		return err
	}

	if opts.Platform == "linux" {
		return copyLinuxICULicense(opts.Root, licenseRoot)
	}

	ffmpegOptional := fmt.Sprintf(`Optional FFmpeg runtime
=======================

UtauTTS does not bundle FFmpeg. Qt Multimedia uses its native backend when
available. If an external Qt Multimedia FFmpeg backend is needed, set the path
in Settings or one of these environment variables before the first launch:

UTAUTTS_FFMPEG_PATH
FFMPEG_PATH
FFMPEG_DIR
FFMPEG_ROOT

The path should point to a directory containing the Qt Multimedia FFmpeg plugin
and its codec libraries. A standalone ffmpeg command-line executable is not a
replacement for that plugin. See the Qt Multimedia and FFmpeg documentation:
https://doc.qt.io/qt-%s/qtmultimedia-index.html
https://ffmpeg.org/legal.html
`, qtDocSeries)
	if err := os.WriteFile(filepath.Join(qtLicenseRoot, "FFmpeg-OPTIONAL.txt"), []byte(ffmpegOptional), 0o644); err != nil {
		return err
	}

	if opts.Platform == "windows" {
		if err := copyWindowsMinGWLicenses(toolsRoot, licenseRoot); err != nil {
			return err
		}
	}
	return nil
}

func linuxQtScanRoots(packageRoot string) []string {
	return []string{
		filepath.Join(packageRoot, "lib"),
		filepath.Join(packageRoot, "plugins"),
		filepath.Join(packageRoot, "qml"),
	}
}

func copyLinuxICULicense(root, licenseRoot string) error {
	src := filepath.Join(root, "licenses", "ICU", "LICENSE.txt")
	if !fileExists(src) {
		return fmt.Errorf("required ICU license file was not found: %s", src)
	}
	dst := filepath.Join(licenseRoot, "ICU", "LICENSE.txt")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return copyFile(src, dst)
}

func copyWindowsMinGWLicenses(toolsRoot, licenseRoot string) error {
	entries, err := os.ReadDir(toolsRoot)
	if err != nil {
		return fmt.Errorf("the Qt SDK MinGW runtime licenses were not found: %s", toolsRoot)
	}
	var candidates []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		dir := filepath.Join(toolsRoot, entry.Name())
		if fileExists(filepath.Join(dir, "licenses", "mingw-w64", "COPYING.MinGW-w64-runtime.txt")) {
			candidates = append(candidates, dir)
		}
	}
	if len(candidates) == 0 {
		return fmt.Errorf("the Qt SDK MinGW runtime licenses were not found: %s", toolsRoot)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(candidates)))
	mingwLicenseRoot := filepath.Join(candidates[0], "licenses")
	mingwFiles := []string{
		"gcc/COPYING",
		"gcc/COPYING.LIB",
		"gcc/COPYING.RUNTIME",
		"mingw-w64/COPYING",
		"mingw-w64/COPYING.MinGW-w64-runtime.txt",
		"mingw-w64/COPYING.MinGW-w64.txt",
		"winpthreads/COPYING",
	}
	dstRoot := filepath.Join(licenseRoot, "MinGW")
	for _, rel := range mingwFiles {
		parts := strings.Split(rel, "/")
		dstName := parts[0] + "-" + parts[1]
		src := filepath.Join(mingwLicenseRoot, filepath.FromSlash(rel))
		if !fileExists(src) {
			return fmt.Errorf("required MinGW license file was not found: %s", src)
		}
		if err := copyFile(src, filepath.Join(dstRoot, dstName)); err != nil {
			return err
		}
	}
	return nil
}
