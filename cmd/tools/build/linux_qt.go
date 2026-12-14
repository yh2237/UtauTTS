package main

import (
	"bytes"
	"debug/elf"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

var linuxQtPlugins = map[string][]string{
	"platforms":                           {"libqxcb.so", "libqwayland-egl.so", "libqwayland-generic.so", "libqoffscreen.so"},
	"xcbglintegrations":                   {"libqxcb-egl-integration.so", "libqxcb-glx-integration.so"},
	"wayland-decoration-client":           {"libbradient.so"},
	"wayland-graphics-integration-client": {"libqt-plugin-wayland-egl.so"},
	"wayland-shell-integration":           {"libxdg-shell.so"},
	"platforminputcontexts":               {"libcomposeplatforminputcontextplugin.so", "libibusplatforminputcontextplugin.so"},
	"imageformats":                        {"libqgif.so", "libqico.so", "libqjpeg.so"},
	"tls":                                 {"libqcertonlybackend.so", "libqopensslbackend.so"},
}

var linuxQtRequiredQMLModules = []string{
	"QtQuick",
	"QtQuick/Controls",
	"QtQuick/Controls/Basic",
	"QtQuick/Controls/Fusion",
	"QtQuick/Dialogs",
	"QtQuick/Layouts",
	"QtQuick/Templates",
}

const linuxGUIRunpath = "$ORIGIN:$ORIGIN/lib"

type qmlImportEntry struct {
	Name         string `json:"name"`
	Type         string `json:"type"`
	Path         string `json:"path"`
	RelativePath string `json:"relativePath"`
}

type linuxQtDeployOptions struct {
	QtRoot     string
	QMLRoots   []string
	ImportDirs []string
	GUIDir     string
	GUIBinary  string
}

func deployLinuxQt(opts linuxQtDeployOptions) error {
	qtRoot, err := filepath.Abs(opts.QtRoot)
	if err != nil {
		return err
	}
	qtLib := filepath.Join(qtRoot, "lib")
	for _, name := range []string{"lib", "plugins", "qml"} {
		if err := os.RemoveAll(filepath.Join(opts.GUIDir, name)); err != nil {
			return err
		}
	}

	var elfRoots []string
	types := make([]string, 0, len(linuxQtPlugins))
	for pluginType := range linuxQtPlugins {
		types = append(types, pluginType)
	}
	sort.Strings(types)
	for _, pluginType := range types {
		for _, name := range linuxQtPlugins[pluginType] {
			src := filepath.Join(qtRoot, "plugins", pluginType, name)
			if !fileExists(src) {
				return fmt.Errorf("Qt plugin was not found: %s", src)
			}
			dst := filepath.Join(opts.GUIDir, "plugins", pluginType, name)
			if err := copyFile(src, dst); err != nil {
				return err
			}
			elfRoots = append(elfRoots, dst)
		}
	}

	modules, err := scanLinuxQMLImports(qtRoot, opts.QMLRoots, opts.ImportDirs)
	if err != nil {
		return err
	}
	qtQML := filepath.Join(qtRoot, "qml")
	for _, rel := range modules {
		if err := copyQMLModuleDir(filepath.Join(qtQML, filepath.FromSlash(rel)), filepath.Join(opts.GUIDir, "qml", filepath.FromSlash(rel))); err != nil {
			return err
		}
	}
	if err := pruneLinuxQtDeploy(opts.GUIDir); err != nil {
		return err
	}
	for _, rel := range linuxQtRequiredQMLModules {
		if !fileExists(filepath.Join(opts.GUIDir, "qml", filepath.FromSlash(rel), "qmldir")) {
			return fmt.Errorf("required QML module %s was not deployed", strings.ReplaceAll(rel, "/", "."))
		}
	}
	err = filepath.WalkDir(filepath.Join(opts.GUIDir, "qml"), func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !d.IsDir() && isELFFile(p) {
			elfRoots = append(elfRoots, p)
		}
		return nil
	})
	if err != nil {
		return err
	}

	elfRoots = append(elfRoots, opts.GUIBinary)
	system, err := copyLinuxQtLibraries(qtLib, filepath.Join(opts.GUIDir, "lib"), elfRoots)
	if err != nil {
		return err
	}
	if err := checkLinuxGUIRunpaths(opts.GUIDir, opts.GUIBinary); err != nil {
		return err
	}
	var external []string
	for _, name := range system {
		if !fileExists(filepath.Join(opts.GUIDir, name)) {
			external = append(external, name)
		}
	}
	fmt.Printf("System libraries required by the GUI: %s\n", strings.Join(external, " "))
	return nil
}

func scanLinuxQMLImports(qtRoot string, qmlRoots, importDirs []string) ([]string, error) {
	scanner := filepath.Join(qtRoot, "libexec", "qmlimportscanner")
	if !fileExists(scanner) {
		return nil, fmt.Errorf("qmlimportscanner was not found under %s", qtRoot)
	}
	qtQML := filepath.Join(qtRoot, "qml")
	var args []string
	for _, root := range qmlRoots {
		args = append(args, "-rootPath", root)
	}
	for _, dir := range append([]string{qtQML}, importDirs...) {
		args = append(args, "-importPath", dir)
	}
	cmd := exec.Command(scanner, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("qmlimportscanner failed: %w\n%s", err, stderr.String())
	}
	return linuxQMLModuleDirs(out, qtQML)
}

func linuxQMLModuleDirs(scannerJSON []byte, qtQML string) ([]string, error) {
	var entries []qmlImportEntry
	if err := json.Unmarshal(scannerJSON, &entries); err != nil {
		return nil, fmt.Errorf("qmlimportscanner output could not be read: %w", err)
	}
	seen := map[string]bool{}
	var dirs []string
	for _, entry := range entries {
		if entry.Type != "module" || entry.Path == "" {
			continue
		}
		rel, err := filepath.Rel(qtQML, entry.Path)
		if err != nil || rel == "." || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
			continue
		}
		rel = filepath.ToSlash(rel)
		if !seen[rel] {
			seen[rel] = true
			dirs = append(dirs, rel)
		}
	}
	sort.Strings(dirs)
	return dirs, nil
}

func copyQMLModuleDir(src, dst string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		srcPath := filepath.Join(src, entry.Name())
		dstPath := filepath.Join(dst, entry.Name())
		info, err := os.Stat(srcPath)
		if err != nil {
			return err
		}
		if info.IsDir() {
			if fileExists(filepath.Join(srcPath, "qmldir")) || entry.Name() == "designer" {
				continue
			}
			if err := copyQMLModuleDir(srcPath, dstPath); err != nil {
				return err
			}
			continue
		}
		if strings.HasSuffix(entry.Name(), ".debug") {
			continue
		}
		if err := copyFile(srcPath, dstPath); err != nil {
			return err
		}
	}
	return nil
}

func pruneLinuxQtDeploy(guiDir string) error {
	controlsDir := filepath.Join(guiDir, "qml", "QtQuick", "Controls")
	for _, style := range qtUnusedControlStyles {
		if err := os.RemoveAll(filepath.Join(controlsDir, style)); err != nil {
			return err
		}
	}
	dialogDir := filepath.Join(guiDir, "qml", "QtQuick", "Dialogs", "quickimpl", "qml")
	for _, style := range qtUnusedDialogStyles {
		if err := os.RemoveAll(filepath.Join(dialogDir, style)); err != nil {
			return err
		}
	}
	for _, dir := range []string{"plugins", "qml"} {
		root := filepath.Join(guiDir, dir)
		if !dirExists(root) {
			continue
		}
		err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			if isPrunedQtFile(d.Name()) {
				return os.Remove(p)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func isELFFile(p string) bool {
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	magic := make([]byte, 4)
	if _, err := f.Read(magic); err != nil {
		return false
	}
	return bytes.Equal(magic, []byte(elf.ELFMAG))
}

func readELFDynamic(p string) (needed, runpath []string, err error) {
	f, err := elf.Open(p)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", p, err)
	}
	defer f.Close()
	needed, err = f.DynString(elf.DT_NEEDED)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", p, err)
	}
	runpaths, err := f.DynString(elf.DT_RUNPATH)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", p, err)
	}
	rpaths, err := f.DynString(elf.DT_RPATH)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", p, err)
	}
	for _, list := range append(runpaths, rpaths...) {
		runpath = append(runpath, strings.Split(list, ":")...)
	}
	return needed, runpath, nil
}

func copyLinuxQtLibraries(qtLib, dstLib string, roots []string) ([]string, error) {
	queue := append([]string(nil), roots...)
	copied := map[string]bool{}
	system := map[string]bool{}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		needed, _, err := readELFDynamic(p)
		if err != nil {
			return nil, err
		}
		for _, name := range needed {
			if copied[name] || system[name] {
				continue
			}
			src := filepath.Join(qtLib, name)
			if !fileExists(src) {
				system[name] = true
				continue
			}
			if qtFFmpegPattern.MatchString(name) || qtSVGPattern.MatchString(name) {
				return nil, fmt.Errorf("%s needs %s, which must not be bundled", p, name)
			}
			dst := filepath.Join(dstLib, name)
			if err := copyFile(src, dst); err != nil {
				return nil, err
			}
			copied[name] = true
			queue = append(queue, dst)
		}
	}
	names := make([]string, 0, len(system))
	for name := range system {
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}

func checkLinuxGUIRunpaths(guiDir, guiBinary string) error {
	_, runpath, err := readELFDynamic(guiBinary)
	if err != nil {
		return err
	}
	if got := strings.Join(runpath, ":"); got != linuxGUIRunpath {
		return fmt.Errorf("%s has RUNPATH %q, want %q", guiBinary, got, linuxGUIRunpath)
	}
	libDir := filepath.Join(guiDir, "lib")
	var files []string
	for _, dir := range []string{"lib", "plugins", "qml"} {
		err := filepath.WalkDir(filepath.Join(guiDir, dir), func(p string, d os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.Type()&os.ModeSymlink != 0 {
				return fmt.Errorf("symbolic links cannot be packaged: %s", p)
			}
			if !d.IsDir() && isELFFile(p) {
				files = append(files, p)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	for _, p := range files {
		needed, runpath, err := readELFDynamic(p)
		if err != nil {
			return err
		}
		reachesLib := filepath.Dir(p) == libDir
		for _, entry := range runpath {
			if !strings.HasPrefix(entry, "$ORIGIN") {
				return fmt.Errorf("%s has a RUNPATH entry outside the package: %s", p, entry)
			}
			resolved := filepath.Clean(filepath.Join(filepath.Dir(p), strings.TrimPrefix(entry, "$ORIGIN")))
			if resolved == libDir {
				reachesLib = true
			}
		}
		if reachesLib {
			continue
		}
		for _, name := range needed {
			if fileExists(filepath.Join(libDir, name)) {
				return fmt.Errorf("%s needs bundled %s but its RUNPATH does not reach lib/", p, name)
			}
		}
	}
	return nil
}
