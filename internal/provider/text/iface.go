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
}

type Provider interface {
	ID() string
	GenerateStoryboard(ctx context.Context, in Input) (*model.Storyboard, error)
}
