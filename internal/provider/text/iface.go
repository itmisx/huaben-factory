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

// VoiceOption 是一把可供挑选的音色。
//
// 单独定义而不直接用 tts.VoiceInfo：编剧包不该反向依赖语音包，
// 二者只在编排层交汇。字段是给模型看的，故按人类可读的措辞给。
type VoiceOption struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Gender string   `json:"gender"`
	Age    string   `json:"age"`
	Traits []string `json:"traits"`
}

type Provider interface {
	ID() string
	GenerateStoryboard(ctx context.Context, in Input) (*model.Storyboard, error)

	// SelectVoices 为每个角色挑一把音色，返回「角色 ID → 音色 ID」。
	//
	// 这是锦上添花，不是关键路径：返回 nil、返回空、返回错误、乃至返回编造的
	// 音色 ID，调用方都必须能照常走完——退回本地规则匹配即可。因此实现不必
	// 重试，也不该把失败往上抛成致命错误。
	SelectVoices(ctx context.Context, cast []model.Character, opts []VoiceOption) (map[string]string, error)
}
