//go:build !windows

package store

// hideIfNeeded 在类 Unix 系统上无需操作：点号前缀本身就是隐藏约定。
func hideIfNeeded(string) error { return nil }
