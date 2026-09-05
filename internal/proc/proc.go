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

// Reveal 在系统文件管理器中定位到该路径。
//
// 做成一个操作而不是「返回一条命令」，是因为 Windows 上根本不该起进程：
// 那条路会同时踩三个坑——分配控制台窗口、explorer 按自己的规则把命令行解析错
// （路径含空格或中文时）、STARTUPINFO 的 SW_HIDE 把资源管理器窗口一并藏掉。
// Windows 侧改为直接调 shell API（Chromium/Electron 的做法），不产生子进程；
// macOS 与 Linux 仍是 open -R / xdg-open。
func Reveal(path string) error { return reveal(path) }

// LookPath 原样转发。放在这里只是为了让 internal/ 能彻底不 import os/exec。
func LookPath(file string) (string, error) { return exec.LookPath(file) }
