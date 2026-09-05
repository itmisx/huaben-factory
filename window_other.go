//go:build !windows

package main

// framelessWindow 只在 Windows 上为真。
//
// macOS 走 MacTitleBarHiddenInset：系统仍画红黄绿三个按钮，我们只让出位置。
// 这里若也置为 true，那三个按钮会跟着消失，窗口将无法关闭。
const framelessWindow = false
