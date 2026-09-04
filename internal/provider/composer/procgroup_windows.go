//go:build windows

package composer

import (
	"os/exec"
	"syscall"
)

// configureProcGroup 让 ffmpeg 独立成组。
// Windows 上取消若不按进程组终止，ffmpeg 会残留成孤儿进程继续占用 CPU。
func configureProcGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}
