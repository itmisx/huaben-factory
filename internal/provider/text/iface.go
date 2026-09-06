// Package text 是编剧 Provider（M2）。
package text

import (
	"context"

	"huaben-factory/internal/model"
)

// Input 是编剧的输入。角色不在其中——角色表是编剧的产出（PRD FR-2.5b）。
type Input struct {
	Topic           string
	Script          string // 与 Topic 二选一：已有脚本时只做分镜化，不改写语义
	DurationTargetS int
	AspectRatio     string
	Style           string

	// Lang 决定绘图提示词与形象锚点用哪种语言（model.PromptLangZH / PromptLangEN）。
	// 英文原是本地 SDXL 的硬约束——其文本编码器 CLIP 只认英文且只吃 77 个 token。
	// 本项目不用本地模型，Seedream 官方明确支持中英文提示词，英文因此不再是必需。
	Lang string

	// OnRetry 在退避重试前回调，形态与 imageprov.Request.OnRetry 一致。
	// 编剧是整条流水线里最长的一步，退避几秒时界面不该是全静止的。可为 nil。
	OnRetry func(attempt int, reason string)
}

type Provider interface {
	ID() string
	GenerateStoryboard(ctx context.Context, in Input) (*model.Storyboard, error)
}
