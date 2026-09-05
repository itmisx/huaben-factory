// 话本工厂 Huaben Factory —— 白板漫画视频生成客户端。
//
// 架构见 docs/technical-design.md：
//   - 只有 internal/services 被注册给前端（自动生成 TS 绑定）；
//   - 领域逻辑在 internal/orchestr 与 internal/pipeline，不 import Wails，可脱离 GUI 单测。
package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"

	"huaben-factory/internal/services"
)

//go:embed all:frontend/dist
var assets embed.FS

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
			ApplicationShouldTerminateAfterLastWindowClosed: true,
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

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
