package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yh2237/UtauTTS/internal/plugin"
)

func installDoctorModels(t *testing.T, root, repoModels string) {
	t.Helper()
	dir := filepath.Join(root, "models")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, role := range plugin.RequiredModelRoles() {
		found, err := filepath.Glob(filepath.Join(repoModels, role.DefaultID+".*"))
		if err != nil || len(found) != 1 {
			t.Fatalf("model %s: %v, %v", role.DefaultID, found, err)
		}
		src := found[0]
		dst := filepath.Join(dir, filepath.Base(src))
		if err := os.Link(src, dst); err == nil {
			continue
		} else if data, readErr := os.ReadFile(src); readErr != nil {
			t.Fatal(readErr)
		} else if err := os.WriteFile(dst, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCLIDoctorReportsPlacementWithoutRunningHelper(t *testing.T) {
	repoModels, err := filepath.Abs(filepath.Join("..", "..", "models"))
	if err != nil {
		t.Fatal(err)
	}
	base := synthesisArgs(t)
	root := base[1]
	installDoctorModels(t, root, repoModels)
	helper := filepath.Join(root, "not-an-executable")
	if err := os.WriteFile(helper, []byte("must not be executed"), 0600); err != nil {
		t.Fatal(err)
	}
	args := append(base[:6:6], "--doctor", "--json", "--openjtalk-engine", helper, "--openjtalk-dictionary", root)
	var stdout, stderr bytes.Buffer
	if code := executeCLI(args, strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("exit=%d, stderr=%q", code, stderr.String())
	}
	response := decodeResponse(t, stdout.Bytes())
	doctor := response["doctor"].(map[string]any)
	checks := doctorChecks(t, doctor)
	if response["ok"] != true || response["result"] != nil || doctor["os"] == "" || doctor["arch"] == "" {
		t.Fatalf("doctor response = %#v", response)
	}
	for _, id := range []string{"world_engine", "model", "voicebank", "openjtalk_engine", "openjtalk_dictionary"} {
		if checks[id]["status"] != "ok" {
			t.Fatalf("check %s = %#v", id, checks[id])
		}
	}
	if checks["openjtalk_engine"]["path"] != helper {
		t.Fatalf("helper path = %#v", checks["openjtalk_engine"])
	}
	stdout.Reset()
	if code := executeCLI(append(base[:6:6], "--doctor"), strings.NewReader(""), &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "world_engine\t") {
		t.Fatalf("text diagnosis: exit=%d, stdout=%q, stderr=%q", code, stdout.String(), stderr.String())
	}
}

func doctorChecks(t *testing.T, doctor map[string]any) map[string]map[string]any {
	t.Helper()
	result := make(map[string]map[string]any)
	for _, raw := range doctor["checks"].([]any) {
		check := raw.(map[string]any)
		result[check["id"].(string)] = check
	}
	return result
}

func TestCLIDoctorKeepsChecksOnFailure(t *testing.T) {
	repoModels, err := filepath.Abs(filepath.Join("..", "..", "models"))
	if err != nil {
		t.Fatal(err)
	}
	base := synthesisArgs(t)
	installDoctorModels(t, base[1], repoModels)
	var stdout, stderr bytes.Buffer
	args := append(base[:6:6], "--doctor", "--json", "--voicebank", filepath.Join(t.TempDir(), "missing"))
	code := executeCLI(args, strings.NewReader(""), &stdout, &stderr)
	response := decodeResponse(t, stdout.Bytes())
	checks := doctorChecks(t, response["doctor"].(map[string]any))
	if code != exitResource || response["ok"] != false || response["error"].(map[string]any)["code"] != "unavailable" || checks["voicebank"]["status"] != "error" || len(checks) < 5 {
		t.Fatalf("failed diagnosis: exit=%d, response=%#v", code, response)
	}
	stdout.Reset()
	args = append(base[2:6:6], "--doctor", "--json")
	if code := executeCLI(args, strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("optional resources: exit=%d, stderr=%q", code, stderr.String())
	}
	checks = doctorChecks(t, decodeResponse(t, stdout.Bytes())["doctor"].(map[string]any))
	if checks["voicebank"]["status"] != "warning" {
		t.Fatalf("unselected voicebank = %#v", checks)
	}
}
