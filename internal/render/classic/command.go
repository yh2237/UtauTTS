//go:build !js

package classic

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// toolCommandは、取り消されたらツールが起こした子プロセスまで止める。
func toolCommand(ctx context.Context, executable, dir string, args []string) (*exec.Cmd, error) {
	if err := checkBatchArgs(executable, args); err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, executable, args...)
	cmd.Dir = dir
	cmd.WaitDelay = 5 * time.Second
	configureCommand(cmd)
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
