package main

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T) (string, string) {
	t.Helper()
	if err := os.MkdirAll("out", 0755); err != nil {
		t.Fatal(err)
	}
	source, err := os.MkdirTemp("out", "cloudflare-fixture-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(source) })
	write := func(name, data string) {
		file := filepath.Join(source, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range hostFiles {
		write(name, "// host")
	}
	write("index.html", `<a href="https://github.com/yh2237/UtauTTS">Source</a><script src="./config.js"></script><script src="./asset-paths.js"></script><script src="./bootstrap.js"></script>`)
	write("web/dist/models/manifest.json", `{"models":["model.json","model.safetensors"]}`)
	write("web/dist/openjtalk/dict-manifest.json", `{"files":["sys.dic"]}`)
	write("web/dist/voice/manifest.json", `{"files":{"音声/a.wav":4}}`)
	write("web/dist/models/model.json", "{}")
	write("web/dist/openjtalk/dict/sys.dic", "dict")
	write("web/dist/voice/音声/a.wav", "RIFF")
	files, err := assetFiles(source)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		if _, err := os.Stat(filepath.Join(source, filepath.FromSlash(name))); os.IsNotExist(err) {
			write(name, "asset")
		}
	}
	output := filepath.Join("out", "cloudflare-test", strings.ReplaceAll(t.Name(), "/", "-"))
	if err := os.RemoveAll(output); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(output) })
	return source, output
}

func TestPackage(t *testing.T) {
	source, output := fixture(t)
	write := func(name, data string) {
		file := filepath.Join(source, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(file), 0755)
		os.WriteFile(file, []byte(data), 0644)
	}
	write("web/dist/out/private.wav", "private")
	write("web/dist/world/utautts-world-mt.worker.js", "// legacy emscripten worker")
	m, err := assemble(source, output, "https://assets.example.test", "v1.2.3-abc-123-1", "current", "v1.2.3", strings.Repeat("a", 40), "releases")
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Assets) == 0 || m.Assets[0].Key == "" {
		t.Fatal("empty assets")
	}
	read := func(name string) string {
		data, err := os.ReadFile(filepath.Join(output, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if !strings.Contains(read("r2/editor.html"), "https://github.com/yh2237/UtauTTS/tree/"+m.Revision) {
		t.Fatal("editor page does not link to this build's source")
	}
	if !strings.Contains(read("r2/editor.html"), `src="/app/releases/v1.2.3-abc-123-1/bootstrap.js"`) {
		t.Fatal("editor page does not load the packaged runtime")
	}
	if !strings.Contains(read("r2/app/config.js"), `"assetBaseURL": "https://assets.example.test/utautts/releases/v1.2.3-abc-123-1/"`) {
		t.Fatal("config does not point at the R2 assets")
	}
	keys := map[string]asset{}
	for _, a := range m.Assets {
		keys[a.Key] = a
	}
	if keys["utautts/releases/v1.2.3-abc-123-1/editor.html"].ContentType != "text/html; charset=utf-8" || keys["utautts/releases/v1.2.3-abc-123-1/app/bootstrap.js"].ContentType != "application/javascript" {
		t.Fatalf("editor files are not uploaded with the release: %v", m.Assets)
	}
	for name, contentType := range map[string]string{"model.json": "application/json", "model.safetensors": "application/octet-stream"} {
		if got := keys["utautts/releases/v1.2.3-abc-123-1/web/dist/models/"+name]; got.ContentType != contentType || got.CacheControl != "" {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if m.Editor != "editor/" || m.Pointer == nil || m.Pointer.Key != "utautts/releases/current.json" || m.Pointer.CacheControl != "no-cache" {
		t.Fatalf("release must replace the current editor pointer: %q %+v", m.Editor, m.Pointer)
	}
	if pointer := read("deployment.json"); !strings.Contains(pointer, `"deployment_id": "v1.2.3-abc-123-1"`) || strings.Contains(pointer, `"assets"`) {
		t.Fatalf("pointer: %s", pointer)
	}
	if _, err := os.Stat(filepath.Join(output, "pages")); !os.IsNotExist(err) {
		t.Fatalf("package still has a Pages directory: %v", err)
	}
	if _, err := os.Stat(filepath.Join(output, "r2", "web", "dist", "out")); !os.IsNotExist(err) {
		t.Fatalf("debug output included: %v", err)
	}
	if _, err := os.Stat(filepath.Join(output, "r2", "utautts.wasm")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(output, "r2", "web", "dist", "world", "utautts-world-mt.worker.js")); err != nil {
		t.Fatalf("optional worker file missing when present in source: %v", err)
	}
	if _, err := assemble(source, output, "https://assets.example.test", "v1.2.3-abc-123-1", "current", "v1.2.3", strings.Repeat("a", 40), "releases"); err == nil || !strings.Contains(err.Error(), "overwrite") {
		t.Fatalf("expected overwrite refusal: %v", err)
	}
}

func TestPackageInvalid(t *testing.T) {
	source, output := fixture(t)
	for _, tc := range []struct{ url, id, alias, channel string }{
		{"relative/assets", "valid", "current", "releases"},
		{"https://name@example.test/", "valid", "current", "releases"},
		{"https://assets.example.test", "../unsafe", "current", "releases"},
		{"https://assets.example.test", "valid", "dev", "releases"},
		{"https://assets.example.test", "valid", "../unsafe", "previews"},
	} {
		_, err := assemble(source, output, tc.url, tc.id, tc.alias, "v1.2.3", strings.Repeat("a", 40), tc.channel)
		if err == nil {
			t.Fatalf("accepted %v", tc)
		}
	}
	if _, err := assemble(source, source, "https://assets.example.test", "valid", "current", "v1.2.3", strings.Repeat("a", 40), "releases"); err == nil {
		t.Fatal("accepted output outside out")
	}
	if _, err := assemble(source, filepath.Join(source, "nested"), "https://assets.example.test", "valid", "current", "v1.2.3", strings.Repeat("a", 40), "releases"); err == nil || !strings.Contains(err.Error(), "separate") {
		t.Fatalf("accepted nested output: %v", err)
	}
	if err := os.Remove(filepath.Join(source, "web/dist/world/utautts-world.wasm")); err != nil {
		t.Fatal(err)
	}
	if _, err := assemble(source, output, "https://assets.example.test", "valid", "current", "v1.2.3", strings.Repeat("a", 40), "releases"); err == nil || !strings.Contains(err.Error(), "missing or invalid") {
		t.Fatalf("expected missing file: %v", err)
	}
	manifestFile := filepath.Join(source, "web", "dist", "models", "manifest.json")
	if err := os.WriteFile(filepath.Join(source, "web", "dist", "world", "utautts-world.wasm"), []byte("asset"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifestFile, []byte(`{"models":["../../../../outside.json"]}`), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := assemble(source, output, "https://assets.example.test", "valid", "current", "v1.2.3", strings.Repeat("a", 40), "releases"); err == nil || !strings.Contains(err.Error(), "missing or invalid") {
		t.Fatalf("expected traversal refusal: %v", err)
	}
}

func TestDeploymentPlan(t *testing.T) {
	sha := strings.Repeat("a", 40)
	for _, tc := range []struct{ event, ref, preview, channel, alias string }{{"push", "refs/tags/v1.2.3", "dev", "releases", "current"}, {"workflow_dispatch", "refs/heads/main", "touch", "previews", "touch"}} {
		plan, err := deploymentPlan(tc.event, tc.ref, tc.preview, sha, "123", "1", "v1.2.3")
		if err != nil || plan["channel"] != tc.channel || plan["alias"] != tc.alias {
			t.Fatalf("%v: %v", plan, err)
		}
	}
	beta, err := deploymentPlan("push", "refs/tags/v1.2.3-beta.1", "dev", sha, "123", "1", "v1.2.3-beta.1")
	if err != nil || beta["channel"] != "previews" || beta["alias"] != "v1-2-3-beta-1" {
		t.Fatalf("beta tag must go to a preview: %v %v", beta, err)
	}
	for _, version := range []string{"v1.2.3-rc.1", "v1.2.3-beta", "v1.2.3+build.1", "v1.2", "v1.2.3.4", "1.2.3", "v１.2.3"} {
		if _, err := deploymentPlan("workflow_dispatch", "refs/heads/main", "dev", sha, "123", "1", version); err == nil {
			t.Fatal(version)
		}
	}
	for _, tc := range []struct{ event, ref, preview, version string }{{"push", "refs/heads/main", "dev", "v1.2.3"}, {"push", "refs/tags/v1.2.4", "dev", "v1.2.3"}, {"workflow_dispatch", "refs/heads/main", "main;command", "v1.2.3"}} {
		if _, err := deploymentPlan(tc.event, tc.ref, tc.preview, sha, "123", "1", tc.version); err == nil {
			t.Fatal(fmt.Sprint(tc))
		}
	}
}

// R2のURLはSigV4の規則で符号化する（「$」が生のままだと署名がR2側の計算と合わず403になる）。
func TestR2ObjectURLUsesSigV4Encoding(t *testing.T) {
	address := r2ObjectURL("acct", "bucket", "utautts/previews/x/web/dist/voice/テスト音源ver1.0/$read")
	req, err := http.NewRequest("PUT", address, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := "/bucket/utautts/previews/x/web/dist/voice/%E3%83%86%E3%82%B9%E3%83%88%E9%9F%B3%E6%BA%90ver1.0/%24read"
	if got := req.URL.EscapedPath(); got != want {
		t.Fatalf("escaped path = %q, want %q", got, want)
	}
	if got := req.URL.RequestURI(); got != want {
		t.Fatalf("request URI = %q, want %q", got, want)
	}
}
