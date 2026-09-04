package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"

	"huaben-factory/internal/orchestr"
	"huaben-factory/internal/services"
	"huaben-factory/internal/store"
)

// deps 是依赖容器，在 main 中构造一次后注入各 Service。
// 构造顺序：paths → store → bus → deps。此处不做任何 I/O 之外的重活，
// 真正的加载在各 Service 的 ServiceStartup 里完成。
func bootstrap() (*services.Deps, error) {
	paths, err := store.NewPaths()
	if err != nil {
		return nil, err
	}
	return services.NewDeps(store.New(paths), orchestr.NewBus()), nil
}

// wailsEmitter 把事件总线接到 Wails 的事件系统上。
// 抽这一层是为了让 orchestr 不 import Wails。
type wailsEmitter struct{ app *application.App }

func (e wailsEmitter) Emit(topic string, data any) { e.app.Event.Emit(topic, data) }
