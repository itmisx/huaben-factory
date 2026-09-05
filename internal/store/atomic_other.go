//go:build !windows

package store

// 类 Unix 的 rename(2) 对已打开的句柄完全无感：别的进程正读着目标文件，
// rename 照样成功。没有「暂时占用」这回事，也就没有值得重试的失败。
func isTransientRename(error) bool { return false }
