//go:build !windows && !js

package classic

import "os/exec"

func configureCommand(_ *exec.Cmd) {}
