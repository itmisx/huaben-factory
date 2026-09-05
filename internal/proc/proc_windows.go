//go:build windows

package proc

import (
	"os/exec"
	"syscall"
)

// CREATE_NO_WINDOW —— 不为子进程创建控制台窗口。syscall 包里没有这个常量。
const createNoWindow = 0x08000000

// configure 一次性设好全部标志。两件事必须写在一起：
//
//   - 隐藏控制台：ffmpeg/ffprobe 是控制台子系统程序（PE 头 Subsystem=3），
//     而本应用是 GUI 子系统（Subsystem=2、自身无控制台），系统会为每个这样的
//     子进程新建一个控制台窗口。
//   - 独立进程组：取消合成时若不按进程组终止，ffmpeg 会残留成孤儿进程占着 CPU。
func configure(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow | syscall.CREATE_NEW_PROCESS_GROUP,
	}
}
