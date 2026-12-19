package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckPublic(t *testing.T) {
	source, output := fixture(t)
	m, err := assemble(source, output, "https://assets.example.test", "verify", "check", "v1.2.3", strings.Repeat("a", 40), "previews")
	if err != nil {
		t.Fatal(err)
	}
	if m.Editor != "editor/previews/check/" || m.Pointer.Key != "utautts/previews/check.json" {
		t.Fatalf("preview editor: %q %+v", m.Editor, m.Pointer)
	}
	for _, test := range []struct {
		name, editor, wantError string
		noIsolation, noCORS     bool
	}{
		{name: "packaged editor"},
		{name: "wrong editor runtime", editor: "<html>wrong runtime</html>", wantError: "packaged runtime"},
		{name: "editor without isolation", noIsolation: true, wantError: "isolated"},
		{name: "asset without CORS", noCORS: true, wantError: "CORS"},
	} {
		t.Run(test.name, func(t *testing.T) {
			r2 := filepath.Join(output, "r2")
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/"+m.Editor || strings.HasPrefix(r.URL.Path, "/app/previews/verify/") {
					if !test.noIsolation {
						w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
						w.Header().Set("Cross-Origin-Embedder-Policy", "credentialless")
					}
					if test.editor != "" && r.URL.Path == "/"+m.Editor {
						fmt.Fprint(w, test.editor)
						return
					}
					file := "editor.html"
					if r.URL.Path != "/"+m.Editor {
						file = "app/" + strings.TrimPrefix(r.URL.Path, "/app/previews/verify/")
					}
					http.ServeFile(w, r, filepath.Join(r2, filepath.FromSlash(file)))
					return
				}
				if strings.HasPrefix(r.URL.Path, "/r2/") {
					for _, asset := range m.Assets {
						if r.URL.Path == "/r2/"+asset.Path {
							if !test.noCORS {
								w.Header().Set("Access-Control-Allow-Origin", "*")
							}
							w.Header().Set("Content-Type", asset.ContentType)
							w.Header().Set("Content-Length", fmt.Sprint(asset.Size))
							return
						}
					}
				}
				http.NotFound(w, r)
			}))
			defer server.Close()
			m.AssetBaseURL = server.URL + "/r2/"
			if err := writeJSON(filepath.Join(output, "upload-manifest.json"), m); err != nil {
				t.Fatal(err)
			}
			err := checkPublic(output, server.URL, server.Client())
			if test.wantError == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), test.wantError) {
				t.Fatalf("expected %q, got %v", test.wantError, err)
			}
		})
	}
}
