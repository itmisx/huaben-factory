//go:build windows

package store

import (
	"errors"
	"os"
	"syscall"
	"testing"
)

// 本机（macOS）跑不到这条，但它把「哪些错误码算占用」这份意图写进代码，
// 并且随 `GOOS=windows go vet` 一起被类型检查。
func TestIsTransientRename(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"访问被拒", &os.LinkError{Err: syscall.ERROR_ACCESS_DENIED}, true},
		{"共享冲突", &os.LinkError{Err: errorSharingViolation}, true},
		{"文件加锁", &os.LinkError{Err: errorLockViolation}, true},
		{"内存映射", &os.LinkError{Err: errorUserMappedFile}, true},
		{"文件不存在", &os.LinkError{Err: syscall.Errno(2)}, false},
		{"非 errno", errors.New("boom"), false},
		{"nil", nil, false},
	}
	for _, c := range cases {
		if got := isTransientRename(c.err); got != c.want {
			t.Errorf("%s: isTransientRename = %v，期望 %v", c.name, got, c.want)
		}
	}
}
