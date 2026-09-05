//go:build windows

package proc

import (
	"os/exec"
	"syscall"
)

// CREATE_NO_WINDOW —— 不为子进程创建控制台。
// syscall 包里没有这个常量，只能自己定义。
const createNoWindow = 0x08000000

func hide(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	// 两个一起设：HideWindow 走 STARTF_USESHOWWINDOW + SW_HIDE，
	// CreationFlags 从源头就不建控制台。后者更彻底，前者兜底。
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= createNoWindow
}
