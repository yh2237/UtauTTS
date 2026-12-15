//go:build !js

package classic

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

type toolRunner struct {
	executable string
	wine       string
	workDir    string
	wineDir    string
	stopWine   func()
}

func windowsTool(path string) bool {
	return runtime.GOOS != "windows" && strings.EqualFold(filepath.Ext(path), ".exe")
}

func wineLauncher() (string, error) {
	name := strings.TrimSpace(os.Getenv("UTAUTTS_WINE"))
	if name == "" {
		return "", fmt.Errorf("set UTAUTTS_WINE to the Wine executable to use Windows tools")
	}
	path, err := exec.LookPath(name)
	if err != nil {
		return "", fmt.Errorf("UTAUTTS_WINE: %w", err)
	}
	return filepath.Abs(path)
}

func newToolRunner(ctx context.Context, executable, workDir string) (toolRunner, error) {
	runner := toolRunner{executable: executable, workDir: workDir}
	if !windowsTool(executable) {
		return runner, nil
	}
	wine, err := wineLauncher()
	if err != nil {
		return runner, err
	}
	runner.wine = wine
	abs, err := filepath.Abs(workDir)
	if err != nil {
		return runner, err
	}
	runner.stopWine = keepWineRunning(ctx, wine, workDir)
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	runner.wineDir, err = runner.winePath(ctx, "-w", abs)
	if err == nil && strings.IndexFunc(runner.wineDir, func(c rune) bool { return c > 127 }) >= 0 {
		if short, e := runner.winePath(ctx, "-s", runner.wineDir); e == nil {
			runner.wineDir = short
		}
	}
	if err != nil {
		runner.close()
	}
	return runner, err
}

func keepWineRunning(ctx context.Context, wine, dir string) func() {
	ctx, cancel := context.WithCancel(ctx)
	cmd, err := toolCommand(ctx, wine, dir, []string{"cmd.exe", "/d", "/q"})
	if err != nil {
		cancel()
		return nil
	}
	input, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return nil
	}
	if err := cmd.Start(); err != nil {
		input.Close()
		cancel()
		return nil
	}
	return func() {
		input.Close()
		timer := time.AfterFunc(2*time.Second, cancel)
		_ = cmd.Wait()
		timer.Stop()
		cancel()
	}
}

func (r toolRunner) close() {
	if r.stopWine != nil {
		r.stopWine()
	}
}

func (r toolRunner) winePath(ctx context.Context, mode, path string) (string, error) {
	cmd, err := toolCommand(ctx, r.wine, r.workDir, []string{"winepath.exe", mode, path})
	if err != nil {
		return "", err
	}
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return "", fmt.Errorf("Wine could not convert %q: %w", path, err)
	}
	result := strings.TrimSpace(string(out))
	if result == "" || strings.ContainsAny(result, "\r\n") {
		return "", fmt.Errorf("unexpected winepath result for %q: %q", path, out)
	}
	return result, nil
}

func (r toolRunner) path(path string) string {
	if r.wine == "" || path == "R" {
		return path
	}
	rel, err := filepath.Rel(r.workDir, path)
	if err != nil {
		return path
	}
	return r.wineDir + "\\" + strings.ReplaceAll(rel, "/", "\\")
}

func (r toolRunner) run(ctx context.Context, timeout time.Duration, dir string, args []string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	executable := r.executable
	if r.wine != "" {
		args[0], args[1] = r.path(args[0]), r.path(args[1])
		args = append([]string{executable}, args...)
		executable = r.wine
	}
	cmd, err := toolCommand(ctx, executable, dir, args)
	if err != nil {
		return "", err
	}
	output := &boundedOutput{max: 64 << 10}
	cmd.Stdout, cmd.Stderr = output, output
	err = cmd.Run()
	detail := strings.TrimSpace(output.String())
	if ctx.Err() != nil {
		return detail, ctx.Err()
	}
	if err != nil && detail != "" {
		err = fmt.Errorf("%w: %s", err, detail)
	}
	return detail, err
}

type boundedOutput struct {
	mu        sync.Mutex
	builder   strings.Builder
	max       int
	truncated bool
}

func (b *boundedOutput) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if remaining := b.max - b.builder.Len(); remaining > 0 {
		if len(data) > remaining {
			b.builder.Write(data[:remaining])
			b.truncated = true
		} else {
			b.builder.Write(data)
		}
	} else if len(data) > 0 {
		b.truncated = true
	}
	return len(data), nil
}

func (b *boundedOutput) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.truncated {
		return b.builder.String() + "\n[output truncated]"
	}
	return b.builder.String()
}

func toolCommand(ctx context.Context, executable, dir string, args []string) (*exec.Cmd, error) {
	if err := checkBatchArgs(executable, args); err != nil {
		return nil, err
	}
	if runtime.GOOS == "windows" && isBatchFile(executable) {
		return batchCommand(ctx, executable, dir, args)
	}
	cmd := exec.CommandContext(ctx, executable, args...)
	cmd.Dir = dir
	cmd.WaitDelay = 5 * time.Second
	configureCommand(cmd)
	return cmd, nil
}

func isBatchFile(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".bat", ".cmd":
		return true
	default:
		return false
	}
}

// batchCommandは、.bat/.cmdのパスに空白があってもcmd.exeで起動できるようにする。
func batchCommand(ctx context.Context, executable, dir string, args []string) (*exec.Cmd, error) {
	if strings.ContainsAny(executable, "\"&|<>^%\r\n") {
		return nil, fmt.Errorf("batch file path %q contains characters cmd.exe interprets", executable)
	}
	line := `cmd.exe /d /s /c ""` + executable + `"`
	for _, arg := range args {
		if arg == "" || strings.ContainsAny(arg, " \t()") {
			line += ` "` + arg + `"`
		} else {
			line += ` ` + arg
		}
	}
	line += `"`
	cmd := exec.CommandContext(ctx, "cmd.exe")
	cmd.Dir = dir
	cmd.WaitDelay = 5 * time.Second
	configureCommand(cmd)
	applyBatchCommandLine(cmd, line)
	return cmd, nil
}

// .bat・.cmdはcmd.exeが引数を読み直すので、cmdのメタ文字を含む引数を渡すとコマンドとして実行されうる。
func checkBatchArgs(executable string, args []string) error {
	switch strings.ToLower(filepath.Ext(executable)) {
	case ".bat", ".cmd":
	default:
		return nil
	}
	for _, arg := range args {
		if strings.ContainsAny(arg, "\"&|<>^%\r\n") {
			return fmt.Errorf("argument %q cannot be passed to a batch file", arg)
		}
	}
	return nil
}
