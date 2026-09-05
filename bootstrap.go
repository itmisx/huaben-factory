package main

import (
	"context"

	"github.com/wailsapp/wails/v3/pkg/application"

	"huaben-factory/internal/config"
	"huaben-factory/internal/ffbin"
	"huaben-factory/internal/orchestr"
	"huaben-factory/internal/services"
	"huaben-factory/internal/store"
)

// deps 是依赖容器，在 main 中构造一次后注入各 Service。
// 构造顺序：paths → settings → store → bus → providers → runner。
//
// 这里必须把 settings 先加载出来：Provider 组由配置决定，而 Service 的
// ServiceStartup 晚于 bootstrap，等到那时再装配就赶不上首个 run。
// ConfigService.ServiceStartup 会再 Load 一次，是幂等的。
func bootstrap() (*services.Deps, error) {
	paths, err := store.NewPaths()
	if err != nil {
		return nil, err
	}
	cfg := config.New(paths)
	if err := cfg.Load(); err != nil {
		return nil, err
	}

	st := store.New(paths)
	bus := orchestr.NewBus()

	// 启动时探一次 ffmpeg，结果存进缓存供后续复用。
	// 探测要起两个子进程，而 SystemService 启动后还会探一次——不共享的话
	// 冷启动就白付两遍。
	ff := &ffbin.Cache{}
	info := ff.Refresh(context.Background(), cfg.Get(config.KeyFfmpegPath))

	// 缺凭据不阻断启动：对应通道为 nil，设置页的 Ready 会告知哪一步不可用。
	prov, _ := orchestr.BuildProvidersWith(context.Background(), cfg, info)

	// 并发闸容量在此固定：运行中的 goroutine 持有 channel，
	// 中途替换会让容量漂移，故并发设置的改动需重启生效。
	gates := orchestr.NewGates(
		cfg.Int(config.KeyImageConcurrency, 2),
		cfg.Int(config.KeyTTSConcurrency, 2),
	)
	runner := orchestr.NewRunner(st, bus, prov, gates)
	d := services.NewDeps(st, bus, runner, cfg)
	d.FF = ff
	return d, nil
}

// wailsEmitter 把事件总线接到 Wails 的事件系统上。
// 抽这一层是为了让 orchestr 不 import Wails。
type wailsEmitter struct{ app *application.App }

func (e wailsEmitter) Emit(topic string, data any) { e.app.Event.Emit(topic, data) }
