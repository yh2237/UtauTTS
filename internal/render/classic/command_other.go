//go:build !windows && !js

package classic

import "os/exec"

func applyBatchCommandLine(*exec.Cmd, string) {}
