package main

import (
	"context"

	"github.com/wailsapp/wails/v3/pkg/application"

	"huaben-factory/internal/ffbin"
	"huaben-factory/internal/orchestr"
	"huaben-factory/internal/provider/composer"
	"huaben-factory/internal/provider/image"
	"huaben-factory/internal/provider/text"
	"huaben-factory/internal/provider/tts"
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
	st := store.New(paths)
	bus := orchestr.NewBus()

	// M1 用 fake 三件套：不联网、不计费，即可跑通全链路。
	// M2 接入真实 Provider 时只换这里，编排层不动。
	ff := ffbin.Detect(context.Background(), "")
	prov := orchestr.Providers{
		Text:  text.NewFake(),
		Image: image.NewFake(),
		TTS:   tts.NewFake(),
	}
	if ff.Found {
		prov.FfprobePath = ff.FfprobePath // 时长以实测为准
		// 合成器依赖 ffmpeg 与中文字体；任一缺失则第⑤步不可用，
		// 但①—④步照常工作（PRD FR-8.10b 的降级要求）
		if c, err := composer.NewFFmpeg(ff.FfmpegPath, ff.PickVideoEncoder()); err == nil {
			prov.Composer = c
		}
	}
	runner := orchestr.NewRunner(st, bus, prov, orchestr.NewGates(2, 2))
	return services.NewDeps(st, bus, runner), nil
}

// wailsEmitter 把事件总线接到 Wails 的事件系统上。
// 抽这一层是为了让 orchestr 不 import Wails。
type wailsEmitter struct{ app *application.App }

func (e wailsEmitter) Emit(topic string, data any) { e.app.Event.Emit(topic, data) }
