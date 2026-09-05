//go:build windows

package store

import (
	"errors"
	"syscall"
)

// 文件占用类错误码。只有 ERROR_ACCESS_DENIED 在 stdlib 里有常量，
// 其余三个自己声明——形式与 internal/proc/proc_windows.go 的 createNoWindow 一致，
// 为三个整数引入 golang.org/x/sys 不划算。
const (
	errorSharingViolation = syscall.Errno(32)   // 另一进程正以不兼容的共享模式打开该文件
	errorLockViolation    = syscall.Errno(33)   // 文件被加锁
	errorUserMappedFile   = syscall.Errno(1224) // 文件被内存映射，索引器常见
)

// isTransientRename 判断该失败是否值得退避重试。
//
// 注意 ERROR_ACCESS_DENIED 是个双关：既可能是杀软临时持有句柄（重试有用），
// 也可能是真正的 ACL 拒绝或只读文件（重试永远无用）。因此退避总长必须有上限。
func isTransientRename(err error) bool {
	var e syscall.Errno
	if !errors.As(err, &e) {
		return false
	}
	switch e {
	case syscall.ERROR_ACCESS_DENIED, errorSharingViolation, errorLockViolation, errorUserMappedFile:
		return true
	}
	return false
}
