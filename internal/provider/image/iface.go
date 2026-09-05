// Package image 是画面生成 Provider（M3）。
package image

import "context"

// Request 是单格出图的入参。
type Request struct {
	PromptEN  string
	Negative  string
	Width     int
	Height    int
	Seed      int64
	RefImages []string // 角色定妆图，按后端能力使用
	OutPath   string   // 落盘位置（绝对路径）

	// OnRetry 在每次退避重试前回调，attempt 从 1 起。
	// 限流退避可能等上十几秒，不上报的话界面只显示「绘制中」，
	// 看不出是在等重试还是卡死了。可为 nil。
	OnRetry func(attempt int, reason string)
}

// Result 回传实际使用的 seed。故事板只把它当出图凭据存档，不会在下次
// 重绘时拿回来复用——钉住旧 seed 会让「重绘」原样返回同一张图。
type Result struct {
	Path     string
	SeedUsed int64
	Backend  string
}

type Provider interface {
	ID() string
	GeneratePanel(ctx context.Context, req Request) (*Result, error)
}
