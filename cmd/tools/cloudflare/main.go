package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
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

const pageLimit = 25 << 20
const immutableCache = "public, max-age=31536000, immutable"

// referencePrefixは、参照照合のモデル（tools/web-reference/export.pyの出力）を置くR2の場所。
// モデルは大きいので配信ごとには置かず、書き出し直したときだけ版を上げる。
const referencePrefix = "utautts/reference/2026-11-03"

// isolationHeadersは、参照照合の推論を複数スレッドで動かすためのcross-origin isolation。
// R2から読む素材にCORPが要らないよう、COEPはcredentiallessにする（対応しないブラウザは1スレッドで動く）。
const isolationHeaders = "  Cross-Origin-Opener-Policy: same-origin\n  Cross-Origin-Embedder-Policy: credentialless\n"

type asset struct {
	Path        string `json:"path"`
	Key         string `json:"key"`
	Size        int64  `json:"size"`
	SHA256      string `json:"sha256"`
	ContentType string `json:"content_type"`
}

type manifest struct {
	Version      string  `json:"version"`
	Revision     string  `json:"revision"`
	Channel      string  `json:"channel"`
	DeploymentID string  `json:"deployment_id"`
	AssetBaseURL string  `json:"asset_base_url"`
	R2Prefix     string  `json:"r2_prefix"`
	Site         bool    `json:"site,omitempty"`
	Assets       []asset `json:"assets,omitempty"`
}

func inside(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && (rel == "." || (!filepath.IsAbs(rel) && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))))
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
	channel, branch := "previews", "preview-"+label
	if production {
		channel, branch = "releases", "main"
	}
	return map[string]string{"channel": channel, "branch": branch, "deployment_id": fmt.Sprintf("%s-%s-%s-%s", label, revision[:12], runID, attempt), "version": version, "revision": revision}, nil
}

func readJSON(file string, value any) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(strings.TrimPrefix(string(data), "\ufeff")), value)
}
func writeJSON(file string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(file, append(data, '\n'), 0644)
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
	}
	if kind := mime.TypeByExtension(filepath.Ext(file)); kind != "" {
		return kind
	}
	return "application/octet-stream"
}
func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

// copySiteはビルド済みのサイトをPagesの/へ置く。エディタと配備情報の場所は使わせず、404.htmlはサイトのものにする。
func copySite(siteDir, pages string) error {
	if _, err := os.Stat(filepath.Join(siteDir, "index.html")); err != nil {
		return fmt.Errorf("%s has no index.html: %w", siteDir, err)
	}
	return filepath.Walk(siteDir, func(file string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		rel, err := filepath.Rel(siteDir, file)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "_headers" || rel == "deployment.json" || strings.HasPrefix(rel, "editor/") || strings.HasPrefix(rel, "app/") {
			return fmt.Errorf("site must not provide %s", rel)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("site file is not a regular file: %s", rel)
		}
		dst := filepath.Join(pages, filepath.FromSlash(rel))
		if rel == "404.html" {
			if err := os.Remove(dst); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
		return copyFile(file, dst)
	})
}

// assembleはPages（/にsiteDirのサイト、/editor/にエディタ）とR2の配置を作る。siteDirが空ならサイトは置かない。
func assemble(source, output, publicURL, id, version, revision, channel, siteDir string) (manifest, error) {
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
	if inside(absSource, absOutput) || inside(absOutput, absSource) {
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
	result = manifest{Version: version, Revision: revision, Channel: channel, DeploymentID: id, R2Prefix: "utautts/" + channel + "/" + id}
	result.AssetBaseURL = strings.TrimRight(publicURL, "/") + "/" + result.R2Prefix + "/"
	app := filepath.Join(output, "pages", "app", id)
	if err := os.MkdirAll(app, 0755); err != nil {
		return result, err
	}
	for _, name := range hostFiles {
		if err := copyFile(filepath.Join(source, name), filepath.Join(app, name)); err != nil {
			return result, err
		}
	}
	config, _ := json.Marshal(map[string]string{"assetBaseURL": result.AssetBaseURL,
		"referenceBaseURL": strings.TrimRight(publicURL, "/") + "/" + referencePrefix + "/"})
	if err := os.WriteFile(filepath.Join(app, "config.js"), []byte("globalThis.UtauTTSConfig = "+strings.ReplaceAll(string(config), `":"`, `": "`)+";\n"), 0644); err != nil {
		return result, err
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
		page = strings.ReplaceAll(page, old, `src="../app/`+id+`/`+name+`"`)
	}
	pages := filepath.Join(output, "pages")
	if err := os.MkdirAll(filepath.Join(pages, "editor"), 0755); err != nil {
		return result, err
	}
	headers := "/*\n  X-Content-Type-Options: nosniff\n/\n  Cache-Control: no-cache\n/index.html\n  Cache-Control: no-cache\n/editor/\n  Cache-Control: no-cache\n/editor/index.html\n  Cache-Control: no-cache\n/deployment.json\n  Cache-Control: no-cache\n/app/*\n  Cache-Control: " + immutableCache + "\n/assets/*\n  Cache-Control: " + immutableCache + "\n" +
		"/editor/*\n" + isolationHeaders + "/app/*\n" + isolationHeaders
	for file, value := range map[string]string{"editor/index.html": page, "404.html": "<!doctype html><meta charset=utf-8><title>404</title>Not found\n", "_headers": headers} {
		if err := os.WriteFile(filepath.Join(pages, filepath.FromSlash(file)), []byte(value), 0644); err != nil {
			return result, err
		}
	}
	if siteDir != "" {
		if err := copySite(siteDir, pages); err != nil {
			return result, fmt.Errorf("copy site: %w", err)
		}
		result.Site = true
	}
	for _, name := range deps {
		file, _ := checkedFile(source, name)
		data, err := os.ReadFile(file)
		if err != nil {
			return result, err
		}
		dst := filepath.Join(output, "r2", filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
			return result, err
		}
		if err := os.WriteFile(dst, data, 0644); err != nil {
			return result, err
		}
		sum := sha256.Sum256(data)
		result.Assets = append(result.Assets, asset{name, result.R2Prefix + "/" + name, int64(len(data)), hex.EncodeToString(sum[:]), contentType(file)})
	}
	if err := writeJSON(filepath.Join(output, "upload-manifest.json"), result); err != nil {
		return result, err
	}
	public := result
	public.Assets = nil
	if err := writeJSON(filepath.Join(pages, "deployment.json"), public); err != nil {
		return result, err
	}
	err = filepath.Walk(pages, func(file string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.Mode().IsRegular() && info.Size() > pageLimit {
			return fmt.Errorf("Pages asset exceeds 25 MiB: %s", file)
		}
		return nil
	})
	if err != nil {
		return result, err
	}
	fmt.Printf("R2: %d files\nAsset URL: %s\n", len(result.Assets), result.AssetBaseURL)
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
func checkPublic(output, pagesURL string, client *http.Client) error {
	m, err := loadManifest(output)
	if err != nil {
		return err
	}
	u, err := url.Parse(pagesURL)
	if err != nil {
		return err
	}
	origin := u.Scheme + "://" + u.Host
	base := strings.TrimRight(pagesURL, "/") + "/"
	_, data, err := requestPublic(client, base+"deployment.json", "GET", "")
	if err != nil {
		return err
	}
	var served manifest
	if err := json.Unmarshal(data, &served); err != nil {
		return err
	}
	if served.DeploymentID != m.DeploymentID {
		return errors.New("Pages is serving a different deployment")
	}
	_, html, err := requestPublic(client, base+"editor/", "GET", "")
	if err != nil {
		return err
	}
	if !strings.Contains(string(html), "app/"+m.DeploymentID+"/bootstrap.js") {
		return errors.New("Pages editor does not reference the packaged runtime")
	}
	if m.Site {
		_, site, err := requestPublic(client, base, "GET", "")
		if err != nil {
			return err
		}
		if !strings.Contains(strings.ToLower(string(site)), "<html") {
			return errors.New("Pages website did not return an HTML page")
		}
	}
	for _, name := range hostFiles {
		if _, _, err := requestPublic(client, base+path.Join("app", m.DeploymentID, name), "HEAD", ""); err != nil {
			return err
		}
	}
	if err := checkAssets(output, origin, client); err != nil {
		return err
	}
	fmt.Printf("Pages entry point and R2 public assets verified: %s\n", base)
	return nil
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("expected plan, package, package-reference, upload, verify, or verify-assets")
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
		for _, key := range []string{"channel", "branch", "deployment_id", "version", "revision"} {
			fmt.Printf("%s=%s\n", key, values[key])
		}
		return nil
	case "package":
		source := f.String("source", "build/web-release", "")
		output := f.String("output", "out/cloudflare", "")
		publicURL := f.String("public-url", "", "")
		id := f.String("deployment-id", "", "")
		version := f.String("version", "", "")
		revision := f.String("revision", "", "")
		channel := f.String("channel", "", "")
		site := f.String("site", "", "")
		if err := f.Parse(args[1:]); err != nil {
			return err
		}
		_, err := assemble(*source, *output, *publicURL, *id, *version, *revision, *channel, *site)
		return err
	case "package-reference":
		source := f.String("source", "web/dist/reference", "")
		output := f.String("output", "out/cloudflare-reference", "")
		if err := f.Parse(args[1:]); err != nil {
			return err
		}
		return packageReference(*source, *output)
	case "upload", "verify", "verify-assets":
		output := f.String("output", "out/cloudflare", "")
		bucket := f.String("bucket", os.Getenv("CF_R2_BUCKET"), "")
		account := f.String("account-id", os.Getenv("CLOUDFLARE_ACCOUNT_ID"), "")
		pagesURL := f.String("pages-url", "", "")
		origin := f.String("origin", "", "")
		if err := f.Parse(args[1:]); err != nil {
			return err
		}
		if args[0] == "upload" {
			return upload(*output, *bucket, *account)
		}
		client := &http.Client{Timeout: 60 * time.Second}
		if args[0] == "verify" {
			return checkPublic(*output, *pagesURL, client)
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
		sum := sha256.Sum256(data)
		result.Assets = append(result.Assets, asset{name, referencePrefix + "/" + name, int64(len(data)), hex.EncodeToString(sum[:]), contentType(file)})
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
