// Package proc 是本项目启动子进程的**唯一**入口。
//
// 存在的理由是 SysProcAttr 必须只有一处能写。它是个结构体指针，谁后写谁覆盖：
// 曾经 composer 里 configureProcGroup 整体赋值一个新的 SysProcAttr，把先设好的
// 隐藏窗口标志连同结构体一起替换掉，于是合成时 ffmpeg 照样弹控制台——而这在
// macOS 上完全看不出来。把两件事合到一个函数里，就没有先后顺序可言了。
//
// internal/ 下除本包外禁止 import "os/exec"，由 guard_test.go 把这条守住。
package proc

import (
	"context"
	"os/exec"
)

// Cmd 是 exec.Cmd 的别名。有了它，internal/ 下就完全不必再 import os/exec。
type Cmd = exec.Cmd

// Command 等价于 exec.Command，并按平台配置好 SysProcAttr。
func Command(name string, arg ...string) *exec.Cmd {
	cmd := exec.Command(name, arg...)
	configure(cmd)
	return cmd
}

// CommandContext 等价于 exec.CommandContext，并按平台配置好 SysProcAttr。
func CommandContext(ctx context.Context, name string, arg ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, arg...)
	configure(cmd)
	return cmd
}

// RevealCmd 构造「在文件管理器中定位到该路径」的命令。
//
// 单独一个入口，而不是让调用方拼参数，原因有两条，且都只在 Windows 上成立：
//
//   - 不能加隐藏窗口标志。HideWindow 走的是 STARTF_USESHOWWINDOW + SW_HIDE，
//     这个值会传给子进程的第一个窗口。对 ffmpeg 这类无窗口的控制台程序无所谓，
//     但资源管理器是 GUI 程序——它的窗口会被直接隐藏，表现为「点了没反应」。
//   - explorer 不按标准 argv 解析命令行，路径含空格或中文时，Go 默认的整体加引号
//     形式会被它解析错，于是打开「文档」或什么都不做。只能自己拼原始命令行。
func RevealCmd(path string) *Cmd { return revealCmd(path) }

// LookPath 原样转发。放在这里只是为了让 internal/ 能彻底不 import os/exec。
func LookPath(file string) (string, error) { return exec.LookPath(file) }
