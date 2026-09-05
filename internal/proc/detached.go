//go:build !windows

package proc

import "os/exec"

// startDetached 启动后不等结果。
// Wait 放到后台只为回收进程表项——文件管理器的退出码没有参考价值。
func startDetached(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
