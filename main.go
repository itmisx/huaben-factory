// 话本工厂 Huaben Factory —— 白板漫画视频生成客户端。
//
// 架构见 docs/technical-design.md：
//   - 只有 internal/services 下的 Service 会被注册给前端（自动生成 TS 绑定）；
//   - 领域逻辑在 internal/pipeline / internal/provider，不 import Wails，可脱离 GUI 单测。
package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// 前端构建产物打包进二进制。
//
//go:embed all:frontend/dist
var assets embed.FS

// 由 -ldflags "-X main.version=..." 注入，关于页展示（FR-1.11）。
var (
	version   = "0.1.0-dev"
	buildTime = "unknown"
)

func main() {
	// app 需要先声明：SingleInstance 的回调里要引用它。
	var app *application.App
	var mainWindow *application.WebviewWindow

	app = application.New(application.Options{
		Name:        "话本工厂",
		Description: "白板漫画视频生成器",

		Services: []application.Service{
			// M1 占位。后续按 docs/technical-design.md §3 替换为:
			//   ProjectService / StoryService / ConfigService
			//   VoiceService / SystemService / ArtifactService(Route:"/artifacts")
			application.NewService(&GreetService{}),
		},

		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},

		// FR-1.7 单实例：重复启动时聚焦已有窗口，避免两个进程写同一份数据。
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "com.huaben.factory",
			OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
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

	// FR-1.1 单窗口，最小尺寸 1100×720。
	mainWindow = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:      "main",
		Title:     "话本工厂",
		Width:     1280,
		Height:    840,
		MinWidth:  1100,
		MinHeight: 720,
		URL:       "/",
	})

	log.Printf("话本工厂 %s (built %s)", version, buildTime)

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
