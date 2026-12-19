package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/yh2237/UtauTTS/cmd/tools/internal/toolutil"
)

var hostFiles = []string{"config.js", "asset-paths.js", "bootstrap.js", "engine-loader.js", "engine-worker.js", "utautts.js", "qtloader.js"}

var (
	releaseVersionPattern = regexp.MustCompile(releaseVersion)
	revisionPattern       = regexp.MustCompile(`^[0-9a-f]{40}$`)
	numericPattern        = regexp.MustCompile(`^[0-9]+$`)
	previewPattern        = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)
	deploymentIDPattern   = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,159}$`)
)

const immutableCache = "public, max-age=31536000, immutable"

// referencePrefixは、参照照合のモデル（tools/web-reference/export.pyの出力）を置くR2の場所。
// モデルは大きいので配信ごとには置かず、書き出し直したときだけ版を上げる。
const referencePrefix = "utautts/reference/2026-11-03"

type asset struct {
	Path         string `json:"path"`
	Key          string `json:"key"`
	Size         int64  `json:"size"`
	SHA256       string `json:"sha256"`
	ContentType  string `json:"content_type"`
	CacheControl string `json:"cache_control,omitempty"`
}

type manifest struct {
	Version      string  `json:"version"`
	Revision     string  `json:"revision"`
	Channel      string  `json:"channel"`
	DeploymentID string  `json:"deployment_id"`
	AssetBaseURL string  `json:"asset_base_url"`
	R2Prefix     string  `json:"r2_prefix"`
	Editor       string  `json:"editor"`
	Assets       []asset `json:"assets,omitempty"`
	Pointer      *asset  `json:"pointer,omitempty"`
}

// releaseVersionは正式版（vX.X.X）とベータ版（vX.X.X-beta.N）の版の形式。
const releaseVersion = `^v[0-9]+\.[0-9]+\.[0-9]+(-beta\.[0-9]+)?$`

func deploymentPlan(event, ref, preview, revision, runID, attempt, version string) (map[string]string, error) {
	if !releaseVersionPattern.MatchString(version) {
		return nil, errors.New("appinfo version must have the form vX.X.X or vX.X.X-beta.N")
	}
	if !revisionPattern.MatchString(revision) {
		return nil, errors.New("revision must be a full git SHA")
	}
	if !numericPattern.MatchString(runID) || !numericPattern.MatchString(attempt) {
		return nil, errors.New("run id and attempt must be numeric")
	}
	tagged := event == "push" && strings.HasPrefix(ref, "refs/tags/")
	production := false
	label := preview
	if tagged {
		tag := strings.TrimPrefix(ref, "refs/tags/")
		if !releaseVersionPattern.MatchString(tag) {
			return nil, errors.New("release tag must have the form vX.X.X or vX.X.X-beta.N")
		}
		if tag != version {
			return nil, fmt.Errorf("tag %s differs from appinfo version %s", tag, version)
		}
		// ベータ版は本番ではなく、タグ名のプレビューへ出す。
		production = !strings.Contains(tag, "-")
		label = tag
		if !production {
			label = strings.NewReplacer(".", "-").Replace(tag)
		}
	} else if event == "workflow_dispatch" {
		if !previewPattern.MatchString(preview) {
			return nil, errors.New("preview name must be 1-40 lowercase letters, digits or hyphens")
		}
	} else {
		return nil, errors.New("deployments require a release tag or a manual preview")
	}
	channel, alias := "previews", label
	if production {
		channel, alias = "releases", "current"
	}
	return map[string]string{"channel": channel, "alias": alias, "deployment_id": fmt.Sprintf("%s-%s-%s-%s", label, revision[:12], runID, attempt), "version": version, "revision": revision}, nil
}

func readJSON(file string, value any) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(strings.TrimPrefix(string(data), "\ufeff")), value)
}
func jsonBytes(value any) ([]byte, error) {
	data, err := json.MarshalIndent(value, "", "  ")
	return append(data, '\n'), err
}
func writeJSON(file string, value any) error {
	data, err := jsonBytes(value)
	if err != nil {
		return err
	}
	return os.WriteFile(file, data, 0644)
}
func checkedFile(root, relative string) (string, error) {
	base, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	file, err := filepath.Abs(filepath.Join(base, filepath.FromSlash(relative)))
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(base, file)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
		return "", fmt.Errorf("missing or invalid release file: %s", relative)
	}
	info, err := os.Stat(file)
	if err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("missing or invalid release file: %s", relative)
	}
	realBase, err := filepath.EvalSymlinks(base)
	if err != nil {
		return "", err
	}
	realFile, err := filepath.EvalSymlinks(file)
	if err != nil {
		return "", err
	}
	rel, err = filepath.Rel(realBase, realFile)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("missing or invalid release file: %s", relative)
	}
	return file, nil
}
func assetFiles(source string) ([]string, error) {
	files := []string{"utautts.wasm"}
	for _, name := range []string{"utautts.wasm", "wasm_exec.js", "fs-shim.js", "openjtalk-bridge.js", "world-bridge.js", "openjtalk/utautts-openjtalk.js", "openjtalk/utautts-openjtalk.wasm", "world/utautts-world.js", "world/utautts-world.wasm", "world/utautts-world-mt.js", "world/utautts-world-mt.wasm", "reference-inference.js", "ort/ort.wasm.min.js", "ort/ort-wasm-simd-threaded.mjs", "ort/ort-wasm-simd-threaded.wasm", "ort/ort.webgpu.min.js", "ort/ort-wasm-simd-threaded.asyncify.mjs", "ort/ort-wasm-simd-threaded.asyncify.wasm", "openjtalk/dict-manifest.json", "models/manifest.json", "voice/manifest.json"} {
		files = append(files, "web/dist/"+name)
	}
	// Emscripten 3.1.56は .worker.js を出力するが、Emscripten 6系は出力しないため存在時のみ含める。
	if _, err := checkedFile(source, "web/dist/world/utautts-world-mt.worker.js"); err == nil {
		files = append(files, "web/dist/world/utautts-world-mt.worker.js")
	}
	for _, spec := range []struct{ manifest, field, prefix string }{
		{"web/dist/openjtalk/dict-manifest.json", "files", "web/dist/openjtalk/dict/"},
		{"web/dist/models/manifest.json", "models", "web/dist/models/"},
		{"web/dist/voice/manifest.json", "files", "web/dist/voice/"},
	} {
		file, err := checkedFile(source, spec.manifest)
		if err != nil {
			return nil, err
		}
		var values map[string]json.RawMessage
		if err := readJSON(file, &values); err != nil {
			return nil, err
		}
		var names []string
		if err := json.Unmarshal(values[spec.field], &names); err != nil {
			var named map[string]json.RawMessage
			if err = json.Unmarshal(values[spec.field], &named); err != nil {
				return nil, err
			}
			for name := range named {
				names = append(names, name)
			}
		}
		for _, name := range names {
			files = append(files, spec.prefix+name)
		}
	}
	sort.Strings(files)
	return files, nil
}
func contentType(file string) string {
	switch strings.ToLower(filepath.Ext(file)) {
	case ".wasm":
		return "application/wasm"
	case ".js", ".mjs":
		return "application/javascript"
	case ".json":
		return "application/json"
	case ".wav":
		return "audio/wav"
	case ".html":
		return "text/html; charset=utf-8"
	}
	if kind := mime.TypeByExtension(filepath.Ext(file)); kind != "" {
		return kind
	}
	return "application/octet-stream"
}

func assemble(source, output, publicURL, id, alias, version, revision, channel string) (manifest, error) {
	var result manifest
	if err := toolutil.RequireUnderOut(output, "output", false); err != nil {
		return result, err
	}
	absSource, err := filepath.Abs(source)
	if err != nil {
		return result, err
	}
	absOutput, err := filepath.Abs(output)
	if err != nil {
		return result, err
	}
	if toolutil.Inside(absSource, absOutput) || toolutil.Inside(absOutput, absSource) {
		return result, fmt.Errorf("source and output must be separate directories")
	}
	if _, err := os.Stat(output); err == nil {
		return result, fmt.Errorf("refusing to overwrite %s", output)
	} else if !errors.Is(err, os.ErrNotExist) {
		return result, err
	}
	if !deploymentIDPattern.MatchString(id) {
		return result, errors.New("deployment id must be a single URL-safe path component")
	}
	if channel != "releases" && channel != "previews" {
		return result, errors.New("invalid channel")
	}
	if !previewPattern.MatchString(alias) || (channel == "releases" && alias != "current") {
		return result, errors.New("alias must be current for releases, or 1-40 lowercase letters, digits or hyphens for previews")
	}
	u, err := url.Parse(publicURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return result, errors.New("R2 public URL must be an absolute HTTP(S) directory URL without credentials")
	}
	deps, err := assetFiles(source)
	if err != nil {
		return result, err
	}
	for _, name := range append(append(append([]string{}, hostFiles...), "index.html"), deps...) {
		if _, err := checkedFile(source, name); err != nil {
			return result, err
		}
	}
	result = manifest{Version: version, Revision: revision, Channel: channel, DeploymentID: id, R2Prefix: "utautts/" + channel + "/" + id, Editor: "editor/"}
	if channel == "previews" {
		result.Editor += "previews/" + alias + "/"
	}
	result.AssetBaseURL = strings.TrimRight(publicURL, "/") + "/" + result.R2Prefix + "/"
	add := func(name string, data []byte) error {
		dst := filepath.Join(output, "r2", filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, data, 0644); err != nil {
			return err
		}
		result.Assets = append(result.Assets, asset{Path: name, Key: result.R2Prefix + "/" + name, Size: int64(len(data)), SHA256: toolutil.SHA256Hex(data), ContentType: contentType(name)})
		return nil
	}
	config, _ := json.Marshal(map[string]string{"assetBaseURL": result.AssetBaseURL,
		"referenceBaseURL": strings.TrimRight(publicURL, "/") + "/" + referencePrefix + "/"})
	for _, name := range hostFiles {
		data := []byte("globalThis.UtauTTSConfig = " + strings.ReplaceAll(string(config), `":"`, `": "`) + ";\n")
		if name != "config.js" {
			if data, err = os.ReadFile(filepath.Join(source, name)); err != nil {
				return result, err
			}
		}
		if err := add("app/"+name, data); err != nil {
			return result, err
		}
	}
	html, err := os.ReadFile(filepath.Join(source, "index.html"))
	if err != nil {
		return result, err
	}
	page := string(html)
	for _, name := range []string{"config.js", "asset-paths.js", "bootstrap.js"} {
		old := `src="./` + name + `"`
		if !strings.Contains(page, old) {
			return result, fmt.Errorf("index.html is missing %s", old)
		}
		page = strings.ReplaceAll(page, old, `src="/app/`+channel+`/`+id+`/`+name+`"`)
	}
	if err := add("editor.html", []byte(page)); err != nil {
		return result, err
	}
	for _, name := range deps {
		file, _ := checkedFile(source, name)
		data, err := os.ReadFile(file)
		if err != nil {
			return result, err
		}
		if err := add(name, data); err != nil {
			return result, err
		}
	}
	public := result
	public.Assets = nil
	pointer, err := jsonBytes(public)
	if err != nil {
		return result, err
	}
	if err := os.WriteFile(filepath.Join(output, "deployment.json"), pointer, 0644); err != nil {
		return result, err
	}
	result.Pointer = &asset{Path: "deployment.json", Key: "utautts/" + channel + "/" + alias + ".json", Size: int64(len(pointer)),
		SHA256: toolutil.SHA256Hex(pointer), ContentType: "application/json", CacheControl: "no-cache"}
	if err := writeJSON(filepath.Join(output, "upload-manifest.json"), result); err != nil {
		return result, err
	}
	fmt.Printf("R2: %d files\nAsset URL: %s\nEditor: /%s\n", len(result.Assets), result.AssetBaseURL, result.Editor)
	return result, nil
}
func loadManifest(output string) (manifest, error) {
	var m manifest
	err := readJSON(filepath.Join(output, "upload-manifest.json"), &m)
	return m, err
}
func requestPublic(client *http.Client, address, method, origin string) (http.Header, []byte, error) {
	var last error
	for attempt := 0; attempt < 5; attempt++ {
		req, err := http.NewRequest(method, address, nil)
		if err != nil {
			return nil, nil, err
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		resp, err := client.Do(req)
		if err == nil {
			body, readErr := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 300 && readErr == nil {
				return resp.Header, body, nil
			}
			last = fmt.Errorf("%s: HTTP %d: %v", address, resp.StatusCode, readErr)
		} else {
			last = err
		}
		if attempt < 4 {
			time.Sleep(time.Duration(1<<attempt) * time.Second)
		}
	}
	return nil, nil, fmt.Errorf("public asset check failed: %s: %w", address, last)
}
func checkAssets(output, origin string, client *http.Client) error {
	m, err := loadManifest(output)
	if err != nil {
		return err
	}
	samples := map[string]bool{"utautts.wasm": true, "web/dist/utautts.wasm": true, "web/dist/fs-shim.js": true, "web/dist/openjtalk/dict-manifest.json": true, "web/dist/models/manifest.json": true, "web/dist/voice/manifest.json": true, "web/dist/openjtalk/utautts-openjtalk.wasm": true, "web/dist/world/utautts-world.wasm": true}
	voice, dict := false, false
	for _, a := range m.Assets {
		if !voice && strings.HasPrefix(a.Path, "web/dist/voice/") && strings.HasSuffix(a.Path, ".wav") {
			samples[a.Path] = true
			voice = true
		}
		if !dict && strings.HasPrefix(a.Path, "web/dist/openjtalk/dict/") {
			samples[a.Path] = true
			dict = true
		}
	}
	if !voice || !dict {
		return errors.New("manifest lacks voice WAV or dictionary")
	}
	for _, a := range m.Assets {
		if !samples[a.Path] {
			continue
		}
		u := m.AssetBaseURL + (&url.URL{Path: a.Path}).EscapedPath()
		h, _, err := requestPublic(client, u, "HEAD", origin)
		if err != nil {
			return err
		}
		if cors := h.Get("Access-Control-Allow-Origin"); cors != "*" && cors != origin {
			return fmt.Errorf("R2 CORS does not allow %s: %s", origin, u)
		}
		if strings.Split(h.Get("Content-Type"), ";")[0] != strings.Split(a.ContentType, ";")[0] {
			return fmt.Errorf("incorrect Content-Type for %s: %s", u, h.Get("Content-Type"))
		}
		if h.Get("Content-Length") != strconv.FormatInt(a.Size, 10) {
			return fmt.Errorf("incorrect Content-Length for %s", u)
		}
	}
	fmt.Printf("R2 public assets verified for %s\n", origin)
	return nil
}
func checkPublic(output, siteURL string, client *http.Client) error {
	m, err := loadManifest(output)
	if err != nil {
		return err
	}
	u, err := url.Parse(siteURL)
	if err != nil {
		return err
	}
	origin := u.Scheme + "://" + u.Host
	app := "/app/" + m.Channel + "/" + m.DeploymentID + "/"
	h, html, err := requestPublic(client, origin+"/"+m.Editor, "GET", "")
	if err != nil {
		return err
	}
	if !strings.Contains(string(html), `src="`+app+`bootstrap.js"`) {
		return errors.New("site editor does not reference the packaged runtime")
	}
	if h.Get("Cross-Origin-Opener-Policy") != "same-origin" || h.Get("Cross-Origin-Embedder-Policy") == "" {
		return errors.New("site editor is not cross-origin isolated")
	}
	for _, name := range hostFiles {
		if _, _, err := requestPublic(client, origin+app+name, "HEAD", ""); err != nil {
			return err
		}
	}
	if err := checkAssets(output, origin, client); err != nil {
		return err
	}
	fmt.Printf("Editor and R2 public assets verified: %s/%s\n", origin, m.Editor)
	return nil
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("expected plan, package, package-reference, upload, publish, verify, or verify-assets")
	}
	f := flag.NewFlagSet(args[0], flag.ContinueOnError)
	switch args[0] {
	case "plan":
		event := f.String("event", "", "")
		ref := f.String("ref", "", "")
		preview := f.String("preview-name", "dev", "")
		revision := f.String("revision", "", "")
		runID := f.String("run-id", "", "")
		attempt := f.String("attempt", "", "")
		appinfo := f.String("appinfo", "internal/appinfo/appinfo.json", "")
		if err := f.Parse(args[1:]); err != nil {
			return err
		}
		var app map[string]any
		if err := readJSON(*appinfo, &app); err != nil {
			return err
		}
		values, err := deploymentPlan(*event, *ref, *preview, *revision, *runID, *attempt, fmt.Sprint(app["version"]))
		if err != nil {
			return err
		}
		for _, key := range []string{"channel", "alias", "deployment_id", "version", "revision"} {
			fmt.Printf("%s=%s\n", key, values[key])
		}
		return nil
	case "package":
		source := f.String("source", "build/web-release", "")
		output := f.String("output", "out/cloudflare", "")
		publicURL := f.String("public-url", "", "")
		id := f.String("deployment-id", "", "")
		alias := f.String("alias", "", "")
		version := f.String("version", "", "")
		revision := f.String("revision", "", "")
		channel := f.String("channel", "", "")
		if err := f.Parse(args[1:]); err != nil {
			return err
		}
		_, err := assemble(*source, *output, *publicURL, *id, *alias, *version, *revision, *channel)
		return err
	case "package-reference":
		source := f.String("source", "web/dist/reference", "")
		output := f.String("output", "out/cloudflare-reference", "")
		if err := f.Parse(args[1:]); err != nil {
			return err
		}
		return packageReference(*source, *output)
	case "upload", "publish", "verify", "verify-assets":
		output := f.String("output", "out/cloudflare", "")
		bucket := f.String("bucket", os.Getenv("CF_R2_BUCKET"), "")
		account := f.String("account-id", os.Getenv("CLOUDFLARE_ACCOUNT_ID"), "")
		siteURL := f.String("site-url", "", "")
		origin := f.String("origin", "", "")
		if err := f.Parse(args[1:]); err != nil {
			return err
		}
		switch args[0] {
		case "upload":
			return upload(*output, *bucket, *account)
		case "publish":
			return publish(*output, *bucket, *account)
		}
		client := &http.Client{Timeout: 60 * time.Second}
		if args[0] == "verify" {
			return checkPublic(*output, *siteURL, client)
		}
		return checkAssets(*output, *origin, client)
	default:
		return fmt.Errorf("unknown command: %s", args[0])
	}
}
func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// packageReferenceは、参照照合のモデルをreferencePrefixに置くための荷物をoutputに作る。uploadでR2へ送る。
func packageReference(source, output string) error {
	if err := toolutil.RequireUnderOut(output, "output", false); err != nil {
		return err
	}
	if _, err := os.Stat(output); err == nil {
		return fmt.Errorf("refusing to overwrite %s", output)
	}
	result := manifest{Channel: "reference", R2Prefix: referencePrefix}
	err := filepath.Walk(source, func(file string, info os.FileInfo, err error) error {
		if err != nil || !info.Mode().IsRegular() {
			return err
		}
		rel, err := filepath.Rel(source, file)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		dst := filepath.Join(output, "r2", filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, data, 0644); err != nil {
			return err
		}
		result.Assets = append(result.Assets, asset{Path: name, Key: referencePrefix + "/" + name, Size: int64(len(data)), SHA256: toolutil.SHA256Hex(data), ContentType: contentType(file)})
		return nil
	})
	if err != nil {
		return err
	}
	if len(result.Assets) == 0 {
		return fmt.Errorf("no reference files in %s", source)
	}
	fmt.Printf("R2: %d files under %s\n", len(result.Assets), referencePrefix)
	return writeJSON(filepath.Join(output, "upload-manifest.json"), result)
}
