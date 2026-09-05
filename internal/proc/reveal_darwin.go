//go:build darwin

package proc

import "os/exec"

func reveal(path string) error { return startDetached(exec.Command("open", "-R", path)) }
