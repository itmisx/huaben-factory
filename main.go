// 话本工厂 Huaben Factory —— 白板漫画视频生成客户端。
//
// 架构见 docs/technical-design.md：
//   - 只有 internal/services 被注册给前端（自动生成 TS 绑定）；
//   - 领域逻辑在 internal/orchestr 与 internal/pipeline，不 import Wails，可脱离 GUI 单测。
package main

import (
	"context"
	"embed"
	"log"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"huaben-factory/internal/notify"
	"huaben-factory/internal/services"
)

//go:embed all:frontend/dist
var assets embed.FS

// 托盘图标。用应用图标本身，1024px 由各平台自行缩放。
//
//go:embed build/appicon.png
var trayIcon []byte

// 由 -ldflags "-X main.version=… -X main.buildTime=…" 注入，关于页展示。
var (
	version   = "0.1.0-dev"
	buildTime = "unknown"
)

func main() {
	deps, err := bootstrap()
	if err != nil {
		log.Fatalf("初始化失败：%v", err)
	}

	var app *application.App
	var mainWindow *application.WebviewWindow

	systemSvc := services.NewSystemServiceLazy(deps)

	app = application.New(application.Options{
		Name:        "话本工厂",
		Description: "白板漫画视频生成器",

		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},

		Services: []application.Service{
			application.NewService(services.NewProjectService(deps)),
			application.NewService(services.NewStoryService(deps)),
			application.NewService(services.NewConfigService(deps)),
			application.NewService(systemSvc),
			// 带 Route 的服务：WebView 通过 http://wails.localhost/artifacts/... 取素材
			application.NewServiceWithOptions(
				services.NewArtifactService(deps),
				application.ServiceOptions{Route: "/artifacts"},
			),
		},

		// 重复启动时聚焦已有窗口，避免两个进程写同一份数据
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "com.huaben.factory",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if mainWindow != nil {
					mainWindow.Show()
					mainWindow.Focus()
				}
			},
		},

		Mac: application.MacOptions{
			// 关窗只是隐藏（见下方 WindowClosing 钩子），窗口并没有真正关闭，
			// 因此这一项本不会触发。置为 false 是第二道保险：真要走到「最后一个
			// 窗口没了」这一步，也该留在托盘里等着，而不是悄悄退出——
			// 那样用户会以为「退出」按钮失灵了。
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
	})

	// 事件总线接到 Wails；此前产生的事件没有订阅者，丢弃即可
	deps.Bus.SetEmitter(wailsEmitter{app: app})
	services.AttachApp(systemSvc, app, version, buildTime)

	mainWindow = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:      "main",
		Title:     "话本工厂",
		Width:     1280,
		Height:    840,
		MinWidth:  1100,
		MinHeight: 720,
		URL:       "/",
		// 见 window_windows.go：Windows 上去掉整个原生边框，按钮由前端自绘
		Frameless: framelessWindow,
		Mac: application.MacWindow{
			// 与系统标题栏合并：内容铺满整个窗口，只留下左上角的红黄绿三个按钮。
			// 前端据此在侧栏顶部让出一条 var(--titlebar-inset) 的空带给它们，
			// 那条带子同时是拖动区——标题栏没了，窗口总得有地方能拖。
			TitleBar: application.MacTitleBarHiddenInset,
		},
	})

	// 关窗只隐藏，真正的退出走托盘菜单。
	//
	// 用 RegisterHook 而不是 OnWindowEvent：HandleWindowEvent 先跑 hook，
	// 任一 hook 取消就直接返回、不再跑 listener——而「真的关掉窗口」正是
	// Wails 自己注册的那个 listener。注册成 listener 则拦不住。
	mainWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if quitting.Load() {
			return // 托盘菜单点了「退出」，放行
		}
		e.Cancel()
		mainWindow.Hide()
	})

	setupTray(app, mainWindow)

	// 通知出口。放在 app 创建之后：底层要从 application.Get() 取应用名。
	// 窗口正在前台时不弹——那时界面上已有反馈，再来一条系统通知是噪音。
	notifier := notify.New()
	notifier.Suppress = func() bool {
		return mainWindow != nil && mainWindow.IsVisible() && mainWindow.IsFocused()
	}
	notifier.Start(context.Background())
	defer notifier.Stop()
	deps.Bus.SetNotifier(notifier)

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

// quitting 区分「用户点了关闭按钮」和「用户点了退出」。
//
// 两者最终都走 WindowClosing：托盘的退出调 app.Quit()，而 Quit 在部分平台上
// 会把窗口一并关掉。没有这个标记，上面的钩子会把退出也一起取消——
// 应用就再也退不出去了。
var quitting atomic.Bool

// setupTray 装上托盘图标与右键菜单。
//
// 它不是可选的：窗口隐藏后任务栏按钮也随之消失，托盘是唯一的回路。
func setupTray(app *application.App, win *application.WebviewWindow) {
	show := func() {
		win.Show()
		win.Focus()
	}

	menu := application.NewMenu()
	menu.Add("显示主窗口").OnClick(func(*application.Context) { show() })
	menu.AddSeparator()
	menu.Add("退出").OnClick(func(*application.Context) {
		quitting.Store(true)
		app.Quit()
	})

	tray := app.SystemTray.New()
	tray.SetIcon(trayIcon)
	tray.SetMenu(menu)
	// Windows 上左键点托盘图标唤回窗口，右键才出菜单（菜单已由 SetMenu 挂上）。
	// macOS 上菜单栏图标左键即出菜单，这个回调不会触发，菜单里的「显示主窗口」
	// 就是那边的入口。
	tray.OnClick(show)
}
