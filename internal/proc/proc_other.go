//go:build !windows

package proc

import "os/exec"

// 类 Unix 下既没有「控制台窗口」这回事，CommandContext 的 Kill 也足以收尾。
func configure(*exec.Cmd) {}
