//go:build !js

package classic

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestToolCommandRejectsCmdMetacharactersForBatchFiles(t *testing.T) {
	for _, arg := range []string{`g5"&echo X&"`, "a|b", "a>b", "%PATH%", "a^b"} {
		if _, err := toolCommand(context.Background(), "resampler.bat", "", []string{"in.wav", arg}); err == nil {
			t.Fatalf("expected error for %q", arg)
		}
	}
	if _, err := toolCommand(context.Background(), "resampler.exe", "", []string{`g5"&echo X&"`}); err != nil {
		t.Fatalf("exe arguments are not reparsed by cmd.exe: %v", err)
	}
	if _, err := toolCommand(context.Background(), "resampler.bat", "", []string{"in.wav", "g-5B60", "!120"}); err != nil {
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
	if err := invokeResampler(context.Background(), toolRunner{executable: bat}, args); err == nil {
		t.Fatal("expected the batch file to be refused")
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("injected command ran")
	}
}

func TestBatchToolRunsFromPathWithSpaces(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("cmd.exe only")
	}
	dir := t.TempDir()
	tool := filepath.Join(dir, "fake tool.bat")
	if err := os.WriteFile(tool, []byte("@exit /b 0\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runner := toolRunner{executable: tool}
	if _, err := runner.run(context.Background(), 10*time.Second, dir, []string{"input.wav", "output.wav"}); err != nil {
		t.Fatalf("batch tool with spaces: %v", err)
	}
}

func TestBoundedOutputTruncatesLargeOutput(t *testing.T) {
	output := &boundedOutput{max: 8}
	if _, err := output.Write([]byte("0123456789abcdef")); err != nil {
		t.Fatal(err)
	}
	if got := output.String(); got != "01234567\n[output truncated]" {
		t.Fatalf("output = %q", got)
	}
}

func TestWineWavtoolPaths(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("Wine host required")
	}
	dir := t.TempDir()
	launcher := filepath.Join(dir, "wine launcher")
	script := "#!/bin/sh\n" + `case "$1" in
 cmd.exe) cat >/dev/null ;;
 winepath.exe) printf '%s\n' 'Z:\work space' ;;
 *) printf '%s\n' "$2" "$3" "$4" ;;
esac
`
	if err := os.WriteFile(launcher, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("UTAUTTS_WINE", launcher)
	ctx := context.Background()
	runner, err := newToolRunner(ctx, filepath.Join(dir, "wav tool.exe"), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer runner.close()
	output := filepath.Join(dir, "result.wav")
	input := filepath.Join(dir, "note.wav")
	if err := writeWavtoolBatch(runner, output, []externalWavtoolItem{{inputWAV: input}}); err != nil {
		t.Fatal(err)
	}
	batch, err := os.ReadFile(filepath.Join(dir, "temp.bat"))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{input, "R"} {
		got, err := runner.run(ctx, time.Second*10, dir, []string{output, file, "12.5"})
		if err != nil {
			t.Fatal(err)
		}
		want := `Z:\work space\note.wav`
		if file == "R" {
			want = "R"
		}
		if got != `Z:\work space\result.wav`+"\n"+want+"\n12.5" || file != "R" && !strings.Contains(string(batch), want) {
			t.Fatalf("args = %q, batch = %q", got, batch)
		}
	}
}
