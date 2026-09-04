//go:build windows

package store

import (
	"syscall"
)

// hideIfNeeded 给目录打上隐藏属性。
// Windows 不认点号前缀的隐藏约定，不打属性的话 ~/.huaben-factory 会直接暴露在用户主目录里。
func hideIfNeeded(path string) error {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	attrs, err := syscall.GetFileAttributes(p)
	if err != nil {
		return err
	}
	if attrs&syscall.FILE_ATTRIBUTE_HIDDEN != 0 {
		return nil
	}
	return syscall.SetFileAttributes(p, attrs|syscall.FILE_ATTRIBUTE_HIDDEN)
}
