//go:build windows

package proc

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

// Windows 上「在文件夹中显示」不起进程，直接调 shell API。
//
// 起 explorer.exe 子进程会同时踩三个坑，而它们都源于「起进程」这个选择本身：
// 分配控制台窗口、命令行被 explorer 按自己的规则解析错（路径含空格或中文时）、
// STARTUPINFO 里的 SW_HIDE 把资源管理器窗口一并藏掉。
// Chromium（因而 Electron 的 shell.showItemInFolder）走的就是下面这条 API 路径。
//
// 全程只用 syscall + LazyDLL，不引入 cgo，交叉编译照旧。
var (
	ole32   = syscall.NewLazyDLL("ole32.dll")
	shell32 = syscall.NewLazyDLL("shell32.dll")

	procCoInitializeEx             = ole32.NewProc("CoInitializeEx")
	procCoUninitialize             = ole32.NewProc("CoUninitialize")
	procCoTaskMemFree              = ole32.NewProc("CoTaskMemFree")
	procSHParseDisplayName         = shell32.NewProc("SHParseDisplayName")
	procSHOpenFolderAndSelectItems = shell32.NewProc("SHOpenFolderAndSelectItems")
)

const (
	sOK                    = 0
	sFALSE                 = 1
	rpcEChangedMode        = 0x80010106 // 本线程已按另一种模式初始化过 COM
	coinitApartmentThreade = 0x2
	coinitDisableOLE1DDE   = 0x4
)

func reveal(path string) error {
	if err := revealViaShell(path); err == nil {
		return nil
	} else if fallbackErr := revealViaExplorer(path); fallbackErr != nil {
		// 兜底也失败才算失败，报的是主路径的原因——那个更有诊断价值
		return err
	}
	return nil
}

// revealViaShell 打开父目录并选中该项，等价于 Chromium 的 ShowItemInFolder。
func revealViaShell(path string) (err error) {
	// COM 是按线程初始化的，且下面的调用必须发生在同一个 OS 线程上
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hr, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreade|coinitDisableOLE1DDE)
	switch hr {
	case sOK, sFALSE:
		defer procCoUninitialize.Call()
	case rpcEChangedMode:
		// 别人已经初始化过了，照常用，但不能由我们来 Uninitialize
	default:
		return fmt.Errorf("CoInitializeEx 失败：HRESULT 0x%x", hr)
	}

	dir, err := parseDisplayName(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer procCoTaskMemFree.Call(dir)

	item, err := parseDisplayName(path)
	if err != nil {
		return err
	}
	defer procCoTaskMemFree.Call(item)

	highlight := [1]uintptr{item}
	hr, _, _ = procSHOpenFolderAndSelectItems.Call(
		dir, 1, uintptr(unsafe.Pointer(&highlight[0])), 0)
	if hr != sOK {
		return fmt.Errorf("SHOpenFolderAndSelectItems 失败：HRESULT 0x%x", hr)
	}
	return nil
}

// parseDisplayName 把文件系统路径转成 shell 的绝对 PIDL。
// 返回值由 COM 分配，调用方负责 CoTaskMemFree。
func parseDisplayName(path string) (uintptr, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, fmt.Errorf("路径无法转为 UTF-16：%w", err)
	}
	var pidl uintptr
	hr, _, _ := procSHParseDisplayName.Call(
		uintptr(unsafe.Pointer(p)), 0, uintptr(unsafe.Pointer(&pidl)), 0, 0)
	if hr != sOK {
		return 0, fmt.Errorf("SHParseDisplayName(%q) 失败：HRESULT 0x%x", path, hr)
	}
	return pidl, nil
}

// revealViaExplorer 是 shell API 失败时的兜底，仍然是老的起进程办法。
// 引号只包路径：explorer 不按标准 argv 解析，整体加引号会被它解析错。
func revealViaExplorer(path string) error {
	cmd := exec.Command("explorer.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine: `explorer.exe /select,"` + path + `"`,
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	// explorer 成功时也返回 1，退出码没有参考价值；Wait 只为回收进程表项
	go func() { _ = cmd.Wait() }()
	return nil
}
