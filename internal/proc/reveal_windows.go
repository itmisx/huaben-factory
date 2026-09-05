//go:build windows

package proc

import (
	"os/exec"
	"syscall"
)

// revealCmd 用资源管理器选中该文件。
//
// 刻意不调 configure：那会带上 SW_HIDE，把资源管理器的窗口一并隐藏。
// CmdLine 自己拼：explorer 不按标准 argv 解析，必须是
//
//	explorer.exe /select,"C:\路径\文件.mp4"
//
// 引号只包路径，不能把 /select, 一起包进去。
func revealCmd(path string) *exec.Cmd {
	cmd := exec.Command("explorer.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine: `explorer.exe /select,"` + path + `"`,
	}
	return cmd
}
