//go:build darwin

package proc

import "os/exec"

func revealCmd(path string) *exec.Cmd { return exec.Command("open", "-R", path) }
