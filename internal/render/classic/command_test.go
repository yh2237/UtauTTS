//go:build !js

package classic

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestToolCommandRejectsCmdMetacharactersForBatchFiles(t *testing.T) {
	for _, arg := range []string{`g5"&echo X&"`, "a|b", "a>b", "%PATH%", "a^b"} {
		if _, err := toolCommand(context.Background(), `C:\tools\resampler.bat`, "", []string{"in.wav", arg}); err == nil {
			t.Fatalf("expected error for %q", arg)
		}
	}
	if _, err := toolCommand(context.Background(), `C:\tools\resampler.exe`, "", []string{`g5"&echo X&"`}); err != nil {
		t.Fatalf("exe arguments are not reparsed by cmd.exe: %v", err)
	}
	if _, err := toolCommand(context.Background(), `C:\tools\resampler.bat`, "", []string{"in.wav", "g-5B60", "!120"}); err != nil {
		t.Fatalf("plain arguments: %v", err)
	}
}

func TestBatchResamplerDoesNotRunInjectedCommand(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("cmd.exe only")
	}
	dir := t.TempDir()
	bat := filepath.Join(dir, "fake.bat")
	marker := filepath.Join(dir, "injected.txt")
	if err := os.WriteFile(bat, []byte("@exit /b 0\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	args := resamplerArgs{input: "in.wav", output: filepath.Join(dir, "out.wav"), flags: `g5"&echo x>"` + marker + `"&"`, tempo: 120}
	if err := invokeResampler(context.Background(), bat, args); err == nil {
		t.Fatal("expected the batch file to be refused")
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("injected command ran")
	}
}
