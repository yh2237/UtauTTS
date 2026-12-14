package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestCMakeCacheUsesOtherQt(t *testing.T) {
	kit := "/home/u/.local/share/utautts/qt/6.8.3/gcc_64/lib/cmake"
	same := "Qt6_DIR:PATH=/home/u/.local/share/utautts/qt/6.8.3/gcc_64/lib/cmake/Qt6\n" +
		"Qt6Core_DIR:PATH=/home/u/.local/share/utautts/qt/6.8.3/gcc_64/lib/cmake/Qt6Core\n" +
		"Qt6Svg_DIR:PATH=Qt6Svg_DIR-NOTFOUND\n" +
		"WrapOpenGL_DIR:PATH=/usr/lib/cmake\n"
	if cmakeCacheUsesOtherQt(same, kit) {
		t.Errorf("cache for the same kit was reported as stale")
	}
	stale := "Qt6_DIR:UNINITIALIZED=/home/u/.local/share/utautts/qt/6.8.3/gcc_64/lib/cmake/Qt6\n" +
		"Qt6Core_DIR:PATH=/home/u/qt610/6.10.3/gcc_64/lib/cmake/Qt6Core\n"
	if !cmakeCacheUsesOtherQt(stale, kit) {
		t.Errorf("cache with another kit was not reported as stale")
	}
}

func TestLinuxQMLModuleDirs(t *testing.T) {
	qtQML := filepath.Join(t.TempDir(), "qml")
	entries := []qmlImportEntry{
		{Name: "QtQuick", Type: "module", Path: filepath.Join(qtQML, "QtQuick")},
		{Name: "QtQuick.Controls", Type: "module", Path: filepath.Join(qtQML, "QtQuick", "Controls")},
		{Name: "QtQuick", Type: "module", Path: filepath.Join(qtQML, "QtQuick")},
		{Name: "UtauTTSStyle", Type: "module", Path: filepath.Join(filepath.Dir(qtQML), "build", "UtauTTSStyle")},
		{Name: "UtauTTS.Media", Type: "module"},
		{Name: "Core.js", Type: "javascript", Path: filepath.Join(qtQML, "QtQuick", "Core.js")},
	}
	data, err := json.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	got, err := linuxQMLModuleDirs(data, qtQML)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"QtQuick", "QtQuick/Controls"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("linuxQMLModuleDirs = %v, want %v", got, want)
	}
}

func TestCopyQMLModuleDirSkipsNestedModules(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src", "QtQuick", "Controls")
	for rel, body := range map[string]string{
		"qmldir":                       "module QtQuick.Controls",
		"libqtquickcontrols2plugin.so": "elf",
		"impl/qmldir":                  "module QtQuick.Controls.impl",
		"Fusion/qmldir":                "module QtQuick.Controls.Fusion",
		"Fusion/Button.qml":            "Button {}",
		"designer/Button.qml":          "Button {}",
		"helpers/Helper.qml":           "Item {}",
		"libplugin.so.debug":           "debug",
	} {
		p := filepath.Join(src, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	dst := filepath.Join(root, "dst")
	if err := copyQMLModuleDir(src, dst); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"qmldir", "libqtquickcontrols2plugin.so", "helpers/Helper.qml"} {
		if !fileExists(filepath.Join(dst, filepath.FromSlash(rel))) {
			t.Errorf("missing %s", rel)
		}
	}
	for _, rel := range []string{"impl", "Fusion", "designer", "libplugin.so.debug"} {
		if _, err := os.Stat(filepath.Join(dst, rel)); err == nil {
			t.Errorf("%s should not be copied", rel)
		}
	}
}

func TestPruneLinuxQtDeploy(t *testing.T) {
	guiDir := t.TempDir()
	keep := []string{
		"qml/QtQuick/Controls/Fusion/qmldir",
		"qml/QtQuick/Controls/Basic/qmldir",
		"plugins/platforms/libqxcb.so",
	}
	drop := []string{
		"qml/QtQuick/Controls/Material/qmldir",
		"qml/QtQuick/Dialogs/quickimpl/qml/+Material/FileDialog.qml",
		"qml/QtQuick/Controls/impl/libqtquickcontrols2materialstyleimplplugin.so",
		"plugins/multimedia/libffmpegmediaplugin.so",
		"plugins/imageformats/libqsvg.so",
		"plugins/iconengines/libQt6Svg.so.6",
	}
	for _, rel := range append(append([]string(nil), keep...), drop...) {
		p := filepath.Join(guiDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := pruneLinuxQtDeploy(guiDir); err != nil {
		t.Fatal(err)
	}
	for _, rel := range keep {
		if !fileExists(filepath.Join(guiDir, filepath.FromSlash(rel))) {
			t.Errorf("%s was removed", rel)
		}
	}
	for _, rel := range drop {
		if fileExists(filepath.Join(guiDir, filepath.FromSlash(rel))) {
			t.Errorf("%s was not removed", rel)
		}
	}
}
