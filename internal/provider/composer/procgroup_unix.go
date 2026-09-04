//go:build !windows

package composer

import "os/exec"

// 类 Unix 下 CommandContext 的 Kill 已足够。
func configureProcGroup(*exec.Cmd) {}
