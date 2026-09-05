// Package notify 发系统通知。
//
// 这里刻意**不**把 Wails 的通知服务注册进 application.Services。
// 服务启动失败会让整个应用起不来（application.go:677 把 ServiceStartup 的
// 错误一路抛到 app.Run，main 里就是 log.Fatal），而这个服务恰恰很容易失败：
// macOS 上没有合法 bundle identifier 就直接报错——也就是说 `go run .`、
// dev server、直接跑 ./bin/huaben-factory 全都起不来；Windows 上它要写
// HKCU 注册表，写不进去同样报错。
//
// 拿「任务完成时弹个通知」换掉「应用能不能打开」，这笔账不划算。
// 所以生命周期自己管：起不来就记下来，之后所有 Notify 静默跳过。
package notify

import (
	"context"
	"log/slog"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

// Notifier 是系统通知出口。零值不可用，须经 New。
type Notifier struct {
	svc   *notifications.NotificationService
	ready atomic.Bool

	// Suppress 返回 true 时不发通知。用来避开「用户正盯着窗口看」的情形——
	// 那时界面上已经有反馈了，再弹一条系统通知纯属噪音。可为 nil。
	Suppress func() bool
}

func New() *Notifier { return &Notifier{svc: notifications.New()} }

// Start 初始化通知通道。失败不返回错误，只是让后续 Notify 变成空操作。
//
// 必须在 application.New 之后调用：底层实现要从 application.Get() 取应用名。
func (n *Notifier) Start(ctx context.Context) {
	// 连 panic 也接住。Windows 上底层实现会调 application.Get().Config()，
	// 应用还没建起来时那是个空指针；这个包的全部存在意义就是「通知出问题
	// 不能拖垮应用」，那就不该留一条能把进程带走的路径。
	defer func() {
		if r := recover(); r != nil {
			slog.Warn("初始化系统通知时崩溃，已禁用通知", "panic", r)
		}
	}()
	if err := n.svc.ServiceStartup(ctx, application.ServiceOptions{}); err != nil {
		slog.Info("系统通知不可用，已跳过", "err", err)
		return
	}
	n.ready.Store(true)

	// 授权在 macOS 上会弹系统询问框，且首次调用才弹。放后台是因为它会阻塞
	// 到用户点选为止——挡在启动路径上会让窗口迟迟不出现。
	go func() {
		if ok, err := n.svc.RequestNotificationAuthorization(); err != nil || !ok {
			slog.Info("未获得通知授权，通知将不会送达", "err", err)
		}
	}()
}

// Notify 发一条通知。任何失败都只记日志：通知发不出去不该影响正在跑的流水线。
func (n *Notifier) Notify(id, title, body string) {
	if !n.ready.Load() {
		return
	}
	if n.Suppress != nil && n.Suppress() {
		return
	}
	defer func() {
		if r := recover(); r != nil {
			slog.Warn("发送系统通知时崩溃", "panic", r)
		}
	}()
	err := n.svc.SendNotification(notifications.NotificationOptions{
		ID: id, Title: title, Body: body,
	})
	if err != nil {
		slog.Warn("发送系统通知失败", "err", err)
	}
}

// Stop 释放通知通道。未成功启动时是空操作。
func (n *Notifier) Stop() {
	if !n.ready.Load() {
		return
	}
	if err := n.svc.ServiceShutdown(); err != nil {
		slog.Warn("关闭通知服务失败", "err", err)
	}
}
