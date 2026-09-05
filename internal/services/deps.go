// Package services 是唯一被注册进 Wails 的一层，即前端 API 面。
//
// 分层纪律：Wails 会为 Service 的**所有导出方法**生成前端绑定，
// 因此这里只放刻意设计过的 API，内部依赖一律用非导出字段持有。
// 领域逻辑在 internal/orchestr 与 internal/pipeline，那两层不 import Wails，
// 可脱离 GUI 单测，也便于日后加 CLI。
package services

import (
	"context"

	"huaben-factory/internal/config"
	"huaben-factory/internal/ffbin"
	"huaben-factory/internal/orchestr"
	"huaben-factory/internal/store"
)

// Deps 是各 Service 共享的依赖容器，在 bootstrap 时构造一次。
type Deps struct {
	Store  *store.Store
	Bus    *orchestr.Bus
	Runner *orchestr.Runner
	Cfg    *config.Settings
	// FF 是 ffmpeg 探测缓存。放在这里而不是 SystemService 里：探测要起两个子进程，
	// 而 SystemService 有 NewSystemServiceLazy 这种「临时造一个」的用法，
	// 挂在实例上的缓存对那些实例永远是空的，等于白缓存。
	FF *ffbin.Cache
}

func NewDeps(st *store.Store, bus *orchestr.Bus, runner *orchestr.Runner, cfg *config.Settings) *Deps {
	return &Deps{Store: st, Bus: bus, Runner: runner, Cfg: cfg, FF: &ffbin.Cache{}}
}

// FFPath 是用户在设置里手动指定的 ffmpeg 路径，可为空（表示自动探测）。
func (d *Deps) FFPath() string {
	if d.Cfg == nil {
		return ""
	}
	return d.Cfg.Get(config.KeyFfmpegPath)
}

// FFInfo 返回 ffmpeg 探测结果，命中缓存则不起子进程。
// 缓存由启动时的探测填充，改动 ffmpeg 路径后由 RefreshFF 更新。
func (d *Deps) FFInfo(ctx context.Context) ffbin.Info {
	if d.FF == nil {
		return ffbin.Detect(ctx, d.FFPath())
	}
	if info, ok := d.FF.Get(); ok {
		return info
	}
	return d.FF.Refresh(ctx, d.FFPath())
}

// RefreshFF 强制重探并更新缓存。
func (d *Deps) RefreshFF(ctx context.Context) ffbin.Info {
	if d.FF == nil {
		return ffbin.Detect(ctx, d.FFPath())
	}
	return d.FF.Refresh(ctx, d.FFPath())
}
