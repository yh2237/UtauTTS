package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const packageSmokeText = "こんにちは"

type packageLayout struct {
	name         string
	guiZip       string
	serverZip    string
	exe          string
	lib          string
	guiBinary    string
	guiNotice    string
	qmlDir       string
	prunedQtDirs []string
	selfTestEnv  []string
	guiRequired  []string
	guiAbsent    []string
	serverAbsent []string
	utf8Names    bool
	noSymlinks   bool
	skipSelfTest func() string
	check        func(*packageCheck) error
}

type packageCheck struct {
	root       string
	profile    string
	layout     packageLayout
	models     []modelFile
	guiRoot    string
	serverRoot string
	workDir    string
	env        []string
}

func cmdTestPackage(root string, args []string) error {
	fs := flag.NewFlagSet("test-package", flag.ContinueOnError)
	releaseRoot := fs.String("release-root", filepath.Join(root, "release"), "directory that contains the release zips")
	profile := fs.String("profile", "Full", "packaging profile: Full or Japanese")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *profile != "Full" && *profile != "Japanese" {
		return fmt.Errorf("invalid profile %q: expected Full or Japanese", *profile)
	}
	abs, err := filepath.Abs(*releaseRoot)
	if err != nil {
		return err
	}
	return testReleasePackages(root, abs, *profile)
}

func testReleasePackages(root, releaseRoot, profile string) error {
	layout, err := hostPackageLayout()
	if err != nil {
		return err
	}
	models, err := validateModelDirectory(filepath.Join(root, "models"))
	if err != nil {
		return err
	}
	work, err := os.MkdirTemp("", "utautts-package-test-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	if work, err = filepath.EvalSymlinks(work); err != nil {
		return err
	}
	t := &packageCheck{
		root:       root,
		profile:    profile,
		layout:     layout,
		models:     models,
		guiRoot:    filepath.Join(work, "gui"),
		serverRoot: filepath.Join(work, "server"),
		workDir:    filepath.Join(work, "work"),
		env:        packageTestEnv(),
	}
	if err := os.MkdirAll(t.workDir, 0o755); err != nil {
		return err
	}
	for _, pkg := range []struct{ zip, dir string }{{layout.guiZip, t.guiRoot}, {layout.serverZip, t.serverRoot}} {
		path := filepath.Join(releaseRoot, pkg.zip)
		if err := checkPackageZip(path, layout); err != nil {
			return err
		}
		if err := extractPackageZip(path, pkg.dir); err != nil {
			return fmt.Errorf("extracting %s: %w", path, err)
		}
	}
	steps := []func() error{
		t.checkSourceVoicebank,
		func() error { return t.checkPackage(t.guiRoot, true) },
		func() error { return t.checkPackage(t.serverRoot, false) },
		t.checkGUIPackage,
	}
	if layout.check != nil {
		steps = append(steps, func() error { return layout.check(t) })
	}
	steps = append(steps, t.runGUISelfTest, t.runCLI, t.runServer)
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}
	fmt.Printf("%s release package smoke test passed\n", layout.name)
	return nil
}

func packageTestEnv() []string {
	drop := map[string]bool{"LD_LIBRARY_PATH": true, "QT_PLUGIN_PATH": true, "QT_QPA_PLATFORM_PLUGIN_PATH": true, "QML2_IMPORT_PATH": true, "QML_IMPORT_PATH": true}
	var env []string
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if !drop[strings.ToUpper(key)] {
			env = append(env, entry)
		}
	}
	return env
}

func checkPackageZip(path string, layout packageLayout) error {
	r, err := zip.OpenReader(path)
	if err != nil {
		return fmt.Errorf("release archive is missing or unreadable: %w", err)
	}
	defer r.Close()
	if len(r.File) == 0 {
		return fmt.Errorf("release archive is empty: %s", path)
	}
	for _, f := range r.File {
		if f.Name == "licenses/openjtalk" || strings.HasPrefix(f.Name, "licenses/openjtalk/") {
			return fmt.Errorf("Open JTalk licenses are duplicated under a lowercase directory in %s", path)
		}
		if layout.utf8Names && f.Flags&0x800 == 0 && !isASCII(f.Name) {
			return fmt.Errorf("ZIP entry name is not marked as UTF-8 in %s: %q", path, f.Name)
		}
		if layout.noSymlinks && f.Mode()&fs.ModeSymlink != 0 {
			return fmt.Errorf("the updater cannot extract symbolic links: %s in %s", f.Name, path)
		}
	}
	return nil
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

func extractPackageZip(src, dst string) error {
	r, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer r.Close()
	for _, f := range r.File {
		target := filepath.Join(dst, filepath.FromSlash(f.Name))
		if target != dst && !strings.HasPrefix(target, dst+string(filepath.Separator)) {
			return fmt.Errorf("entry escapes the destination: %s", f.Name)
		}
		if err := extractZipEntry(f, target); err != nil {
			return fmt.Errorf("%s: %w", f.Name, err)
		}
	}
	return nil
}

func extractZipEntry(f *zip.File, target string) error {
	mode := f.Mode()
	if mode.IsDir() {
		return os.MkdirAll(target, 0o755)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	if mode&fs.ModeSymlink != 0 {
		link, err := io.ReadAll(rc)
		if err != nil {
			return err
		}
		return os.Symlink(string(link), target)
	}
	perm := mode.Perm()
	if perm == 0 {
		perm = 0o644
	}
	out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, rc); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func (t *packageCheck) checkSourceVoicebank() error {
	archives, err := filepath.Glob(filepath.Join(t.root, "voice", "*.zip"))
	if err != nil {
		return err
	}
	if len(archives) != 1 {
		return fmt.Errorf("expected exactly one source voicebank archive, found %d", len(archives))
	}
	got, err := fileSHA256(archives[0])
	if err != nil {
		return err
	}
	if !strings.EqualFold(got, bundledVoicebankSHA256) {
		return fmt.Errorf("source voicebank hash mismatch: expected %s, got %s", bundledVoicebankSHA256, got)
	}
	return nil
}

func (t *packageCheck) checkPackage(pkg string, gui bool) error {
	l := t.layout
	required := []string{
		"LICENSE", "LICENSE-SCOPE.md", "THIRD_PARTY_NOTICES.txt",
		"licenses/OpenJTalk/MECAB_COPYING.txt",
		"licenses/OpenJTalk/MECAB_NAIST_JDIC_COPYING.txt",
		"licenses/OpenJTalk/OPENJTALK_COPYING.txt",
		"licenses/WORLD/WORLD-LICENSE.txt",
		"licenses/WORLD/OOURA-NOTICE.txt",
		"licenses/WORLD/MACRODEFINITIONS-LICENSE.txt",
		"runtime/" + openJTalkDictName + "/COPYING",
		"runtime/utautts-world-engine" + l.lib,
		"runtime/utautts-openjtalk-engine" + l.lib,
		"models/README.md",
		"resamplers/README.md",
		"wavtools/README.md",
		"utautts-server" + l.exe,
	}
	for _, model := range t.models {
		required = append(required, "models/"+model.Name)
	}
	absent := []string{
		"Dependencies",
		"renderer",
		"licenses/OpenJTalk/DICTIONARY_COPYING.txt",
		"runtime/licenses/OPENSSL-NOTICE.txt",
		"runtime/licenses/OPENSSL-LICENSE.txt",
		"runtime/licenses/ONNXRUNTIME-MANAGED-LICENSE.txt",
		"runtime/licenses/ONNXRUNTIME-MANAGED-THIRD-PARTY-NOTICES.txt",
		"runtime/utautts-worldline-bridge" + l.exe,
		"runtime/utautts-worldline-bridge.runtimeconfig.json",
		"runtime/utautts-diffsinger-bridge" + l.exe,
		"runtime/utautts-openjtalk-features" + l.exe,
	}
	for _, notice := range []string{"THIRD_PARTY_NOTICES-WINDOWS-GUI.txt", "THIRD_PARTY_NOTICES-LINUX-GUI.txt", "THIRD_PARTY_NOTICES-MACOS-GUI.txt"} {
		if gui && notice == l.guiNotice {
			required = append(required, notice)
		} else {
			absent = append(absent, notice)
		}
	}
	if t.profile == "Full" {
		for _, rel := range referencePackageFiles {
			required = append(required, "models/reference/"+rel)
		}
		required = append(required, "licenses/REFERENCE-MODELS.txt", "licenses/CHINESE-REFERENCE-MODEL.txt")
	} else {
		absent = append(absent, "models/reference")
	}
	if gui {
		required = append(required, l.guiRequired...)
		absent = append(absent, l.guiAbsent...)
	} else {
		required = append(required, "README.md")
		absent = append(absent, l.serverAbsent...)
	}
	if err := requirePackageFiles(pkg, required...); err != nil {
		return err
	}
	if err := requirePackageAbsent(pkg, absent...); err != nil {
		return err
	}
	for _, rel := range []string{"LICENSE-SCOPE.md", "THIRD_PARTY_NOTICES.txt", "models/README.md", "resamplers/README.md", "wavtools/README.md"} {
		if err := samePackageFile(filepath.Join(pkg, filepath.FromSlash(rel)), filepath.Join(t.root, filepath.FromSlash(rel))); err != nil {
			return err
		}
	}
	for _, dir := range []string{"resamplers", "wavtools"} {
		entries, err := os.ReadDir(filepath.Join(pkg, dir))
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if entry.Name() != "README.md" {
				return fmt.Errorf("release package contains local files in %s: %s", dir, filepath.Join(pkg, dir, entry.Name()))
			}
		}
	}
	if err := verifyGoLicenses(t.root, "go", nil, pkg, ""); err != nil {
		return fmt.Errorf("packaged Go licenses are invalid in %s: %w", pkg, err)
	}
	if err := t.checkModelNotices(pkg); err != nil {
		return err
	}
	return filepath.WalkDir(pkg, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() && (name == "data" || name == "out" || strings.HasPrefix(name, ".tmp-")) {
			return fmt.Errorf("release package contains ignored training/build data: %s", p)
		}
		return nil
	})
}

func (t *packageCheck) checkModelNotices(pkg string) error {
	modelsRoot := filepath.Join(pkg, "models")
	if _, err := validateModelDirectory(modelsRoot); err != nil {
		return err
	}
	models, err := loadModelNotices(modelsRoot)
	if err != nil {
		return err
	}
	for _, model := range models {
		for _, rel := range model.LicenseNotices {
			if err := samePackageFile(filepath.Join(pkg, filepath.FromSlash(rel)), filepath.Join(t.root, filepath.FromSlash(rel))); err != nil {
				return fmt.Errorf("%s: %w", model.Name, err)
			}
		}
	}
	return nil
}

func (t *packageCheck) checkGUIPackage() error {
	l := t.layout
	required := []string{
		l.guiBinary,
		"tools/utautts-cli" + l.exe,
		"tools/utautts-ustx" + l.exe,
		"tools/utautts-updater" + l.exe,
		"docs/README.md",
		"docs/installation.md",
		"docs/building.md",
		"docs/technical-design.md",
		"licenses/Qt/LGPL-3.0.txt",
		"licenses/Qt/GPL-3.0.txt",
		"licenses/Qt/Qt-SOURCE-OFFER.txt",
		"licenses/Qt/Qt-RELINK-INSTRUCTIONS.txt",
		"licenses/Qt/Qt-THIRD-PARTY-ATTRIBUTIONS.txt",
		"licenses/Qt/Qt-SBOM-MANIFEST.txt",
	}
	if err := requirePackageFiles(t.guiRoot, required...); err != nil {
		return err
	}
	absent := []string{"licenses/Qt/sbom", "licenses/Qt/LGPL-2.1.txt"}
	for _, style := range qtUnusedControlStyles {
		absent = append(absent, l.qmlDir+"/QtQuick/Controls/"+style)
	}
	for _, style := range qtUnusedDialogStyles {
		absent = append(absent, l.qmlDir+"/QtQuick/Dialogs/quickimpl/qml/"+style)
	}
	if err := requirePackageAbsent(t.guiRoot, absent...); err != nil {
		return err
	}
	allowed := map[string]bool{"utautts-cli" + l.exe: true, "utautts-ustx" + l.exe: true, "utautts-updater" + l.exe: true}
	tools, err := os.ReadDir(filepath.Join(t.guiRoot, "tools"))
	if err != nil {
		return err
	}
	for _, tool := range tools {
		if !allowed[tool.Name()] {
			return fmt.Errorf("GUI release package contains an unexpected tool: %s", tool.Name())
		}
	}
	if l.exe == "" {
		for _, p := range []string{
			filepath.Join(t.guiRoot, filepath.FromSlash(l.guiBinary)),
			filepath.Join(t.guiRoot, "utautts-server"),
			filepath.Join(t.guiRoot, "tools", "utautts-cli"),
			filepath.Join(t.guiRoot, "tools", "utautts-ustx"),
			filepath.Join(t.guiRoot, "tools", "utautts-updater"),
			filepath.Join(t.serverRoot, "utautts-server"),
		} {
			info, err := os.Stat(p)
			if err != nil || info.Mode().Perm()&0o111 == 0 {
				return fmt.Errorf("executable permission is missing: %s", p)
			}
		}
	}
	if _, err := t.bundledVoicebank(); err != nil {
		return err
	}
	return filepath.WalkDir(t.guiRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p == filepath.Join(t.guiRoot, "licenses") {
				return filepath.SkipDir
			}
			return nil
		}
		if qtFFmpegPattern.MatchString(d.Name()) {
			return fmt.Errorf("FFmpeg files must not be bundled: %s", p)
		}
		rel, _ := filepath.Rel(t.guiRoot, p)
		top, _, _ := strings.Cut(filepath.ToSlash(rel), "/")
		for _, dir := range l.prunedQtDirs {
			if top == dir && isPrunedQtFile(d.Name()) {
				return fmt.Errorf("GUI release package contains a pruned Qt file: %s", p)
			}
		}
		return nil
	})
}

func (t *packageCheck) bundledVoicebank() (string, error) {
	entries, err := os.ReadDir(filepath.Join(t.guiRoot, "voice"))
	if err != nil {
		return "", err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			return filepath.Join(t.guiRoot, "voice", entry.Name()), nil
		}
	}
	return "", fmt.Errorf("GUI release package contains no bundled voicebank")
}

func (t *packageCheck) runGUISelfTest() error {
	reason := ""
	if os.Getenv("UTAUTTS_SKIP_GUI_SELF_TEST") == "1" {
		reason = "UTAUTTS_SKIP_GUI_SELF_TEST=1"
	} else if t.layout.skipSelfTest != nil {
		reason = t.layout.skipSelfTest()
	}
	if reason != "" {
		fmt.Printf("Skipping packaged GUI self-test: %s\n", reason)
		return nil
	}
	env := append(append([]string{}, t.env...), "QT_FORCE_STDERR_LOGGING=1")
	env = append(env, t.layout.selfTestEnv...)
	gui := filepath.Join(t.guiRoot, filepath.FromSlash(t.layout.guiBinary))
	if out, err := runPackageCommand(t.guiRoot, env, 2*time.Minute, gui, "--self-test"); err != nil {
		return fmt.Errorf("packaged GUI self-test failed: %w\n%s", err, outputTail(out))
	}
	return nil
}

func (t *packageCheck) runCLI() error {
	voicebank, err := t.bundledVoicebank()
	if err != nil {
		return err
	}
	model, err := defaultModel(t.models, modelKindProsody, "ja")
	if err != nil {
		return err
	}
	cli := filepath.Join(t.guiRoot, "tools", "utautts-cli"+t.layout.exe)
	base := []string{"--voicebank", voicebank, "--text", packageSmokeText, "--method", "waveform-synthesis"}
	for _, run := range []struct {
		name  string
		extra []string
	}{
		{"cli-smoke.wav", nil},
		{"cli-world-pitch.wav", []string{"--prosody", model.ID, "--apply-pitch", "--intonation-strength", "1"}},
	} {
		out := filepath.Join(t.workDir, run.name)
		args := append(append(append([]string{}, base...), run.extra...), "--out", out)
		if log, err := runPackageCommand(t.workDir, t.env, 5*time.Minute, cli, args...); err != nil {
			return fmt.Errorf("packaged CLI failed: %w\n%s", err, outputTail(log))
		}
		if err := requireWAV(out); err != nil {
			return err
		}
	}
	args := append(append([]string{}, base...), "--mora-ms", "NaN", "--out", filepath.Join(t.workDir, "nan.wav"))
	log, err := runPackageCommand(t.workDir, t.env, time.Minute, cli, args...)
	if err == nil {
		return fmt.Errorf("packaged CLI accepted NaN input")
	}
	if bytes.Contains(bytes.ToLower(log), []byte("panic")) {
		return fmt.Errorf("packaged CLI panicked on NaN input:\n%s", outputTail(log))
	}
	return nil
}

func (t *packageCheck) runServer() error {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()

	var env []string
	for _, entry := range t.env {
		if key, _, _ := strings.Cut(entry, "="); !strings.EqualFold(key, "PATH") {
			env = append(env, entry)
		}
	}
	logPath := filepath.Join(t.workDir, "server.log")
	logFile, err := os.Create(logPath)
	if err != nil {
		return err
	}
	defer logFile.Close()
	cmd := exec.Command(filepath.Join(t.guiRoot, "utautts-server"+t.layout.exe), "--host", "127.0.0.1", "--port", strconv.Itoa(port))
	cmd.Dir = t.workDir
	cmd.Env = env
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		return err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	defer func() {
		select {
		case <-exited:
		default:
			_ = cmd.Process.Kill()
			<-exited
		}
	}()
	serverLog := func() string {
		data, _ := os.ReadFile(logPath)
		return outputTail(data)
	}

	base := "http://127.0.0.1:" + strconv.Itoa(port)
	client := &http.Client{Timeout: 2 * time.Second}
	deadline := time.Now().Add(30 * time.Second)
	for {
		resp, err := client.Get(base + "/api/health")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				break
			}
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("packaged server health check timed out\n%s", serverLog())
		}
		select {
		case err := <-exited:
			exited <- err
			return fmt.Errorf("packaged server exited during startup: %v\n%s", err, serverLog())
		case <-time.After(200 * time.Millisecond):
		}
	}
	if err := t.exerciseServer(base); err != nil {
		return fmt.Errorf("%w\n%s", err, serverLog())
	}
	return nil
}

func (t *packageCheck) exerciseServer(base string) error {
	model, err := defaultModel(t.models, modelKindProsody, "ja")
	if err != nil {
		return err
	}
	for _, name := range []string{"models", "settings"} {
		data, err := serverRequest(http.MethodGet, base+"/api/"+name, nil, 5*time.Second)
		if err != nil {
			return err
		}
		if err := requireJSONField(data, name); err != nil {
			return err
		}
	}
	voicebankID, err := firstServerVoicebank(base, http.MethodGet, "/api/voicebanks")
	if err != nil {
		return err
	}
	data, err := serverRequest(http.MethodPost, base+"/api/analyze", map[string]any{"text": packageSmokeText, "language": "ja"}, 15*time.Second)
	if err != nil {
		return err
	}
	var analysis struct {
		Reading string            `json:"reading"`
		Morae   []json.RawMessage `json:"morae"`
	}
	if err := json.Unmarshal(data, &analysis); err != nil || analysis.Reading == "" || len(analysis.Morae) == 0 {
		return fmt.Errorf("packaged server analysis returned no reading")
	}
	request := func(extra map[string]any) map[string]any {
		body := map[string]any{"text": packageSmokeText, "voicebank_id": voicebankID, "language": "ja", "method": "waveform-synthesis"}
		maps.Copy(body, extra)
		return body
	}
	for _, body := range []map[string]any{
		request(map[string]any{"mora_duration_ms": 120}),
		request(map[string]any{"model_id": model.ID, "intonation_strength": 1, "apply_pitch": true}),
	} {
		wav, err := serverRequest(http.MethodPost, base+"/api/synthesize/audio", body, 2*time.Minute)
		if err != nil {
			return err
		}
		if len(wav) <= 44 {
			return fmt.Errorf("packaged server synthesis output is empty")
		}
	}
	second := request(nil)
	delete(second, "text")
	second["kana"] = "あ"
	batch, err := serverRequest(http.MethodPost, base+"/api/synthesize/batch", map[string]any{"items": []map[string]any{
		{"name": "first.wav", "request": request(nil)},
		{"name": "second.wav", "request": second},
	}}, 2*time.Minute)
	if err != nil {
		return err
	}
	if err := checkZipBytes(batch); err != nil {
		return fmt.Errorf("packaged server batch output is not a valid zip: %w", err)
	}
	_, err = firstServerVoicebank(base, http.MethodPost, "/api/voicebanks/reload")
	return err
}

func firstServerVoicebank(base, method, path string) (json.RawMessage, error) {
	var body any
	if method == http.MethodPost {
		body = map[string]any{}
	}
	data, err := serverRequest(method, base+path, body, 15*time.Second)
	if err != nil {
		return nil, err
	}
	var voices struct {
		Voicebanks []struct {
			ID json.RawMessage `json:"id"`
		} `json:"voicebanks"`
	}
	if err := json.Unmarshal(data, &voices); err != nil || len(voices.Voicebanks) == 0 {
		return nil, fmt.Errorf("packaged server returned no voicebank from %s", path)
	}
	return voices.Voicebanks[0].ID, nil
}

func serverRequest(method, url string, body any, timeout time.Duration) ([]byte, error) {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
	}
	resp, err := (&http.Client{Timeout: timeout}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s %s returned %s: %s", method, url, resp.Status, outputTail(data))
	}
	return data, nil
}

func requireJSONField(data []byte, name string) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return fmt.Errorf("packaged server returned invalid %s: %w", name, err)
	}
	switch strings.TrimSpace(string(fields[name])) {
	case "", "null", "[]", "{}":
		return fmt.Errorf("packaged server returned no %s", name)
	}
	return nil
}

func checkZipBytes(data []byte) error {
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	if len(r.File) == 0 {
		return fmt.Errorf("archive is empty")
	}
	for _, f := range r.File {
		rc, err := f.Open()
		if err != nil {
			return err
		}
		_, err = io.Copy(io.Discard, rc)
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func runPackageCommand(dir string, env []string, timeout time.Duration, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = env
	cmd.WaitDelay = 10 * time.Second
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		err = fmt.Errorf("timed out after %s", timeout)
	}
	return out, err
}

func outputTail(data []byte) string {
	lines := strings.Split(strings.TrimRight(string(data), "\r\n"), "\n")
	if len(lines) > 100 {
		lines = lines[len(lines)-100:]
	}
	return strings.Join(lines, "\n")
}

func requireWAV(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("synthesis output is missing: %s", path)
	}
	if info.Size() <= 44 {
		return fmt.Errorf("synthesis output is empty: %s", path)
	}
	return nil
}

func requirePackageFiles(base string, rels ...string) error {
	for _, rel := range rels {
		p := filepath.Join(base, filepath.FromSlash(rel))
		if !fileExists(p) {
			return fmt.Errorf("required package file is missing: %s", p)
		}
	}
	return nil
}

func requirePackageAbsent(base string, rels ...string) error {
	for _, rel := range rels {
		p := filepath.Join(base, filepath.FromSlash(rel))
		if _, err := os.Lstat(p); err == nil {
			return fmt.Errorf("release package contains an obsolete or unused file: %s", p)
		}
	}
	return nil
}

func samePackageFile(packaged, source string) error {
	a, err := os.ReadFile(packaged)
	if err != nil {
		return fmt.Errorf("package file is missing: %s", packaged)
	}
	b, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	if !bytes.Equal(a, b) {
		return fmt.Errorf("package contains a stale copy of %s: %s", source, packaged)
	}
	return nil
}

func hostPackageLayout() (packageLayout, error) {
	switch runtime.GOOS {
	case "windows":
		return windowsPackageLayout(), nil
	case "linux":
		return linuxPackageLayout(), nil
	case "darwin":
		return macOSPackageLayout(), nil
	}
	return packageLayout{}, fmt.Errorf("release packages cannot be tested on %s", runtime.GOOS)
}
