//go:build !windows && !darwin

package proc

import "os/exec"

// xdg-open 只能打开目录本身，没有「选中某个文件」的通用协议。
func reveal(path string) error { return startDetached(exec.Command("xdg-open", path)) }
