package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func serveZip(t *testing.T, path string) *httptest.Server {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/download", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/asset", http.StatusFound)
	})
	mux.HandleFunc("/asset", func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "package.zip", time.Time{}, bytes.NewReader(data))
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

func TestPrepareDeltaFetchesOnlyChangedFiles(t *testing.T) {
	zipPath := makeZip(t, map[string]string{
		"utautts.exe":           "new launcher",
		"models/big.bin":        "unchanged model",
		"app/changed.dll":       "new dll",
		"voice/bank/oto.ini":    "bundled",
		"voice/newbank/oto.ini": "new bundled",
		"config.ini":            "default",
	})
	target := filepath.Join(t.TempDir(), "UtauTTS")
	for name, content := range map[string]string{
		"utautts.exe":        "old launcher",
		"models/big.bin":     "unchanged model",
		"app/changed.dll":    "old dll",
		"voice/bank/oto.ini": "user edited",
		"config.ini":         "user",
		"obsolete.txt":       "remove me",
	} {
		writeTestFile(t, filepath.Join(target, filepath.FromSlash(name)), content)
	}

	var wantFetch int64
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range reader.File {
		switch file.Name {
		case "utautts.exe", "app/changed.dll", "voice/newbank/oto.ini":
			wantFetch += int64(file.CompressedSize64)
		}
	}
	reader.Close()

	server := serveZip(t, zipPath)
	preserve := []string{"voice", "config.ini"}
	var lastDone, lastTotal int64
	if err := prepareDelta(server.Client(), target, server.URL+"/download", preserve, func(done, total int64) {
		lastDone, lastTotal = done, total
	}); err != nil {
		t.Fatal(err)
	}
	if lastTotal != wantFetch || lastDone != wantFetch {
		t.Fatalf("progress = %d/%d, want %d/%d", lastDone, lastTotal, wantFetch, wantFetch)
	}
	stage := target + ".stage"
	for name, want := range map[string]string{
		"utautts.exe":           "new launcher",
		"models/big.bin":        "unchanged model",
		"app/changed.dll":       "new dll",
		"voice/newbank/oto.ini": "new bundled",
	} {
		got, err := os.ReadFile(filepath.Join(stage, filepath.FromSlash(name)))
		if err != nil || string(got) != want {
			t.Fatalf("stage %s = %q, %v; want %q", name, got, err, want)
		}
	}

	if err := run(target, "", "", true, 0, "test", preserve, false); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"utautts.exe":           "new launcher",
		"models/big.bin":        "unchanged model",
		"voice/bank/oto.ini":    "user edited",
		"voice/newbank/oto.ini": "new bundled",
		"config.ini":            "user",
	} {
		got, err := os.ReadFile(filepath.Join(target, filepath.FromSlash(name)))
		if err != nil || string(got) != want {
			t.Fatalf("installed %s = %q, %v; want %q", name, got, err, want)
		}
	}
	if _, err := os.Stat(filepath.Join(target, "obsolete.txt")); !os.IsNotExist(err) {
		t.Fatalf("obsolete file survived the update: %v", err)
	}
}

func TestPrepareDeltaUpdatesBundledModelsAndPreservesUserModels(t *testing.T) {
	zipPath := makeZip(t, map[string]string{
		"utautts.exe":            "new launcher",
		"models/bundled-v1.json": "new bundled model",
		"models/README.md":       "new readme",
	})
	target := filepath.Join(t.TempDir(), "UtauTTS")
	for name, content := range map[string]string{
		"utautts.exe":            "old launcher",
		"models/bundled-v1.json": "old bundled model",
		"models/README.md":       "old readme",
		"models/user-v1.json":    "user model",
	} {
		writeTestFile(t, filepath.Join(target, filepath.FromSlash(name)), content)
	}
	server := serveZip(t, zipPath)
	preserve := []string{"models"}
	if err := prepareDelta(server.Client(), target, server.URL+"/download", preserve, func(int64, int64) {}); err != nil {
		t.Fatal(err)
	}
	stage := target + ".stage"
	if got, err := os.ReadFile(filepath.Join(stage, "models", "bundled-v1.json")); err != nil || string(got) != "new bundled model" {
		t.Fatalf("staged bundled model = %q, %v", got, err)
	}
	if err := run(target, "", "", true, 0, "test", preserve, false); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"utautts.exe":            "new launcher",
		"models/bundled-v1.json": "new bundled model",
		"models/README.md":       "new readme",
		"models/user-v1.json":    "user model",
	} {
		got, err := os.ReadFile(filepath.Join(target, filepath.FromSlash(name)))
		if err != nil || string(got) != want {
			t.Fatalf("installed %s = %q, %v; want %q", name, got, err, want)
		}
	}
}

func TestPrepareDeltaRequiresRangeRequests(t *testing.T) {
	data, err := os.ReadFile(makeZip(t, map[string]string{"utautts.exe": "launcher"}))
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(data)
	}))
	defer server.Close()
	target := filepath.Join(t.TempDir(), "UtauTTS")
	writeTestFile(t, filepath.Join(target, "utautts.exe"), "launcher")
	err = prepareDelta(server.Client(), target, server.URL, nil, func(int64, int64) {})
	if !errors.Is(err, errRangeUnsupported) {
		t.Fatalf("prepareDelta error = %v, want errRangeUnsupported", err)
	}
	if _, err := os.Stat(target + ".stage"); !os.IsNotExist(err) {
		t.Fatalf("stage was left behind: %v", err)
	}
}
