package services

import "github.com/wailsapp/wails/v3/pkg/application"

// 编译期断言：ServiceStartup 的签名必须与 Wails 期望的完全一致，
// 否则 Wails 不认它是生命周期钩子，会静默跳过——不会报错，只是永远不执行。
// 这个坑值得用类型系统钉住。
var (
	_ application.ServiceStartup = (*ProjectService)(nil)
	_ application.ServiceStartup = (*StoryService)(nil)
	_ application.ServiceStartup = (*SystemService)(nil)
	_ application.ServiceStartup = (*ConfigService)(nil)
)
