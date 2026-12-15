//go:build windows && !js

package classic

import (
	"os/exec"
	"syscall"
)

func applyBatchCommandLine(cmd *exec.Cmd, line string) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CmdLine = line
}
