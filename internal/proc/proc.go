// Package proc 收拢子进程启动时的平台差异。
//
// 存在的理由只有一条：Windows 上启动控制台子系统的程序（ffmpeg、ffprobe 都是）
// 会给它开一个控制台窗口。本应用是 GUI 程序，表现就是黑框一闪而过——打开
// 应用设置会闪两下，因为 ffbin.Detect 要跑 -version 与 -encoders 两次。
package proc

import "os/exec"

// Hide 让子进程不弹控制台窗口。非 Windows 平台是空操作。
//
// 必须在 cmd.Start/Run/Output 之前调用。
func Hide(cmd *exec.Cmd) { hide(cmd) }
