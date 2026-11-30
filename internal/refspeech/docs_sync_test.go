package refspeech

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestReferenceEnvVarsDocumented ensures reference-matching env vars in code
// stay documented in docs/technical-design.md and no stale UtauWLD reference remains.
func TestReferenceEnvVarsDocumented(t *testing.T) {
	docPath := filepath.Join("..", "..", "docs", "technical-design.md")
	data, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatalf("read %s: %v", docPath, err)
	}
	text := string(data)
	for _, env := range []string{"UTAUTTS_POOL_MODE", "UTAUTTS_REVERSED_POOL", "UTAUTTS_ENCODERS"} {
		if !strings.Contains(text, env) {
			t.Errorf("%s is missing from %s", env, docPath)
		}
	}
	if strings.Contains(text, "UtauWLD") {
		t.Errorf("stale UtauWLD reference found in %s", docPath)
	}
}
