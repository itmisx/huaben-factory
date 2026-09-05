//go:build windows

package main

// framelessWindow 去掉 Windows 的原生标题栏，由前端自绘最小化/最大化/关闭。
//
// Windows 没有 macOS 的 MacTitleBarHiddenInset 那种「只隐藏标题栏、保留系统按钮」，
// 只有全有或全无的 Frameless。代价是三个按钮得自己画（见 WindowControls.vue）；
// 拖动与边缘缩放不用管——Wails 运行时在 Windows 上始终接管（drag.ts），
// 且走 ReleaseCapture + WM_NCLBUTTONDOWN，贴边分屏与最大化手势都还在。
const framelessWindow = true
