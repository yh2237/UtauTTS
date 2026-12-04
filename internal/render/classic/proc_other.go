//go:build !windows && !unix && !js

package classic

import "os/exec"

func configureCommand(_ *exec.Cmd) {}
