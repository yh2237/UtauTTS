package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func cmdTestUpdate(root string, args []string) error {
	fs := flag.NewFlagSet("test-update", flag.ContinueOnError)
	from := fs.String("from", "v1.3.0", "release tag whose updater applies the candidate")
	fromZip := fs.String("from-zip", "", "previous Windows package to use instead of downloading it")
	candidate := fs.String("candidate", filepath.Join(root, "release", "UtauTTS-win-x64.zip"), "candidate Windows package")
	repo := fs.String("repo", os.Getenv("GITHUB_REPOSITORY"), "GitHub repository that hosts the previous release")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if runtime.GOOS != "windows" {
		return fmt.Errorf("the update test uses the Windows package and must run on Windows")
	}
	if *repo == "" {
		*repo = "yh2237/UtauTTS"
	}
	candidateZip, err := filepath.Abs(*candidate)
	if err != nil {
		return err
	}
	if !fileExists(candidateZip) {
		return fmt.Errorf("candidate archive was not found: %s", candidateZip)
	}
	meta, err := checkReleaseMetadata(checkOptions{AppInfoPath: filepath.Join(root, "internal", "appinfo", "appinfo.json")})
	if err != nil {
		return err
	}
	if meta.Version == *from {
		return fmt.Errorf("candidate version must differ from the previous version: %s", meta.Version)
	}

	work, err := os.MkdirTemp("", "utautts-update-test-")
	if err != nil {
		return err
	}
	install := filepath.Join(work, "install")
	defer func() {
		stopProcessesUnder(install)
		if err := os.RemoveAll(work); err != nil {
			fmt.Fprintf(os.Stderr, "warning: could not remove %s: %v\n", work, err)
		}
	}()

	previousZip := *fromZip
	if previousZip == "" {
		download := filepath.Join(work, "download")
		fmt.Printf("Downloading %s from %s\n", *from, *repo)
		cmd := exec.Command("gh", "release", "download", *from, "--repo", *repo, "--pattern", "UtauTTS-win-x64.zip", "--dir", download)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("could not download the %s Windows package: %w", *from, err)
		}
		previousZip = filepath.Join(download, "UtauTTS-win-x64.zip")
	}
	if previousZip, err = filepath.Abs(previousZip); err != nil {
		return err
	}
	reference := filepath.Join(work, "candidate-reference")
	for _, pkg := range []struct{ zip, dir string }{{candidateZip, reference}, {previousZip, install}} {
		if err := extractPackageZip(pkg.zip, pkg.dir); err != nil {
			return fmt.Errorf("extracting %s: %w", pkg.zip, err)
		}
	}
	updater := filepath.Join("tools", "utautts-updater.exe")
	if err := requirePackageFiles(install, updater); err != nil {
		return fmt.Errorf("%s: %w", *from, err)
	}
	if err := requirePackageFiles(reference, updater); err != nil {
		return err
	}

	marker, err := randomMarker()
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(install, "config.ini"), []byte("[update_compatibility]\nmarker="+marker+"\n"), 0o644); err != nil {
		return err
	}
	preserved := map[string]string{
		"voice/update-compatibility/marker.txt":      "voice marker",
		"resamplers/update-compatibility/marker.txt": "resampler marker",
		"wavtools/update-compatibility/marker.txt":   "wavtool marker",
	}
	// v1.7.0以降の updater は renderer を運ばず、それより前は Dependencies を残さない。
	carriesRenderers := dirExists(filepath.Join(install, "renderer"))
	if carriesRenderers {
		preserved["renderer/update-compatibility/marker.txt"] = "renderer marker"
	}
	if dirExists(filepath.Join(install, "Dependencies")) {
		preserved["Dependencies/update-compatibility/marker.txt"] = "vocoder dependency marker"
	}
	for rel, text := range preserved {
		if err := writeFixture(filepath.Join(install, filepath.FromSlash(rel)), []byte(text)); err != nil {
			return err
		}
	}
	if carriesRenderers {
		manifest, _ := json.MarshalIndent(map[string]any{
			"manifest_version": 2,
			"kind":             "synthesis-engine",
			"id":               "update-compatibility",
			"display_name":     "Update compatibility fixture",
			"update_managed":   false,
		}, "", "  ")
		if err := writeFixture(filepath.Join(install, "renderer", "update-compatibility", "renderer.json"), manifest); err != nil {
			return err
		}
	}
	obsolete := filepath.Join(install, "obsolete-update-compatibility.txt")
	if err := os.WriteFile(obsolete, []byte("this file must disappear"), 0o644); err != nil {
		return err
	}

	fmt.Printf("Applying %s with the updater shipped in %s\n", meta.Version, *from)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(install, updater), "-target", install, "-zip", candidateZip, "-version", meta.Version, "-elevated")
	cmd.Dir = work
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("the %s updater timed out", *from)
		}
		return fmt.Errorf("the %s updater failed: %w", *from, err)
	}
	if !waitRemoved(install+".old", 15*time.Second) {
		return fmt.Errorf("old install backup was not removed after relaunch: %s.old", install)
	}
	stopProcessesUnder(install)

	config, err := os.ReadFile(filepath.Join(install, "config.ini"))
	if err != nil || !bytes.Contains(config, []byte(marker)) {
		return fmt.Errorf("configuration marker was not preserved: %s", filepath.Join(install, "config.ini"))
	}
	for rel, text := range preserved {
		got, err := os.ReadFile(filepath.Join(install, filepath.FromSlash(rel)))
		if err != nil || string(got) != text {
			return fmt.Errorf("%s was not preserved", rel)
		}
	}
	if fileExists(obsolete) {
		return fmt.Errorf("an obsolete file from %s survived the update: %s", *from, obsolete)
	}
	want, err := fileSHA256(filepath.Join(reference, updater))
	if err != nil {
		return err
	}
	if got, err := fileSHA256(filepath.Join(install, updater)); err != nil || got != want {
		return fmt.Errorf("the updater executable was not replaced by the candidate package")
	}
	out, err := runPackageCommand(install, nil, time.Minute, filepath.Join(install, "tools", "utautts-cli.exe"), "--version")
	if err != nil || !strings.Contains(string(out), meta.Version) {
		return fmt.Errorf("installed CLI did not report %s: %v\n%s", meta.Version, err, outputTail(out))
	}
	check := &packageCheck{layout: windowsPackageLayout(), guiRoot: install, env: packageTestEnv()}
	if err := check.runGUISelfTest(); err != nil {
		return err
	}
	fmt.Printf("Update compatibility passed: %s -> %s\n", *from, meta.Version)
	return nil
}

func randomMarker() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func writeFixture(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func waitRemoved(path string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		if _, err := os.Lstat(path); os.IsNotExist(err) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func stopProcessesUnder(dir string) {
	const script = `$p = $env:UTAUTTS_STOP_PREFIX
Get-CimInstance Win32_Process | Where-Object { $_.ExecutablePath -and $_.ExecutablePath.StartsWith($p, [StringComparison]::OrdinalIgnoreCase) } | ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue; $_.ProcessId }`
	env := append(os.Environ(), "UTAUTTS_STOP_PREFIX="+strings.TrimRight(dir, `\`)+`\`)
	for attempt := range 10 {
		out, err := runPackageCommand("", env, 30*time.Second, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
		if err == nil && attempt > 1 && len(bytes.TrimSpace(out)) == 0 {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
}
