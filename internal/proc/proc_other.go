//go:build !windows

package proc

import "os/exec"

// 非 Windows 上没有「控制台窗口」这回事，什么都不用做。
func hide(*exec.Cmd) {}
