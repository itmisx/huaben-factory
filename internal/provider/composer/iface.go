// Package composer 是视频合成 Provider（M6）。
package composer

import (
	"context"

	"huaben-factory/internal/model"
)

// Request 描述一次合成。
type Request struct {
	Story    *model.Story
	Dir      string // 故事目录（绝对路径）
	Width    int
	Height   int
	FPS      int
	BurnSubs bool // 字幕烧录开关；关闭时成片内无字幕，仅随 SRT 单独导出
}

type Result struct {
	Path string
	// PosterPath 是成片首帧的绝对路径，可能为空——抽帧失败不影响成片本身。
	PosterPath string
	Engine     string
}

// Progress 回调，0–1。
type Progress func(float64)

type Provider interface {
	ID() string
	Compose(ctx context.Context, req Request, onProgress Progress) (*Result, error)
}
