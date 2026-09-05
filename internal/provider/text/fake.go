package text

import (
	"context"
	"fmt"

	"huaben-factory/internal/model"
)

// Fake 产出结构合法的占位分镜，用于不联网、不计费的全链路冒烟。
// 它必须满足与真实编剧相同的约束，否则冒烟跑通了不等于真实链路能跑通：
//   - 总格数 = ceil(时长/6)
//   - 每格 visual_prompt_en 以风格锚点开头，且含 "no text"
//   - 出场角色的 appearance_en 逐字复用 characters[] 中的值
type Fake struct{}

func NewFake() *Fake { return &Fake{} }

func (f *Fake) ID() string { return "fake" }

// 风格锚点分两档，逐格复用同一段以保证跨格风格一致。
//
// 两档共享「白板 + 黑色墨线 + 纯白底 + 细线 + 简形」的骨架，差别只在上色：
// 黑白档显式写 no color，淡彩档改为少量平涂色块并禁止渐变——若不显式禁止，
// 模型容易滑向写实插画，与白板手绘的观感冲突。
const anchorBaseEN = "whiteboard doodle comic strip, black ink hand-drawn sketch on plain white background, " +
	"thin outline, simple cartoon shapes, "

const anchorBaseZH = "白板手绘漫画分镜，纯白背景上的黑色墨线手绘草图，细线条，简单卡通造型，"

const (
	anchorMonoEN  = anchorBaseEN + "no shading, no color, clean minimal board illustration"
	anchorColorEN = anchorBaseEN + "soft flat pastel color fills on key objects only, " +
		"limited palette, no gradients, no shading, clean minimal board illustration"

	anchorMonoZH  = anchorBaseZH + "不上色，无阴影，干净简洁的白板插画"
	anchorColorZH = anchorBaseZH + "仅给关键物体平涂少量淡彩，配色克制，无渐变，无阴影，干净简洁的白板插画"
)

// 画面内禁止出现文字：白板漫画的文字全部由字幕层呈现。
const (
	negativeEN = "no text, no words, no letters, no watermark"
	negativeZH = "画面内不要出现任何文字、字母或水印"
)

// StyleAnchor 返回该风格档、该语言的锚点。
// 未知取值一律退回「英文 + 黑白」——那是唯一被实跑验证过的组合，宁可保守。
func StyleAnchor(style, lang string) string {
	if lang == model.PromptLangZH {
		if style == model.StyleColor {
			return anchorColorZH
		}
		return anchorMonoZH
	}
	if style == model.StyleColor {
		return anchorColorEN
	}
	return anchorMonoEN
}

// Negative 返回该语言的否定串。
func Negative(lang string) string {
	if lang == model.PromptLangZH {
		return negativeZH
	}
	return negativeEN
}

func (f *Fake) GenerateStoryboard(ctx context.Context, in Input) (*model.Storyboard, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	dur := in.DurationTargetS
	if dur <= 0 {
		dur = 60
	}
	panels := (dur + 5) / 6 // ceil(dur/6)
	if panels < 3 {
		panels = 3
	}

	sun := model.Character{
		ID: "sun", Name: "小太阳",
		AppearanceCN: "微笑的太阳，戴墨镜，白板简笔画风",
		AppearanceEN: "smiling sun wearing sunglasses, whiteboard doodle style",
	}
	sb := &model.Storyboard{
		Version: 1, Title: titleOf(in),
		DurationTargetS: dur,
		AspectRatio:     orDefault(in.AspectRatio, model.AspectLandscape),
		Style:           orDefault(in.Style, model.DefaultStyle),
		Characters:      []model.Character{sun},
	}
	for i := 0; i < panels; i++ {
		id := fmt.Sprintf("p%02d", i+1)
		lines := []model.Line{
			{Speaker: model.SpeakerNarrator, Text: fmt.Sprintf("这是第 %d 段旁白，用于验证时间轴与字幕。", i+1)},
		}
		if i%3 == 1 { // 间隔安排角色对白，覆盖多说话人的场景
			lines = append(lines, model.Line{Speaker: sun.ID, Text: "让我来告诉你！"})
		}
		sb.Panels = append(sb.Panels, model.Panel{
			PanelID: id, Scene: fmt.Sprintf("场景 %d", i+1),
			SceneDescCN: fmt.Sprintf("第 %d 格的中文画面描述，供人审阅。", i+1),
			// 风格锚点在前、角色形象逐字复用、否定串在后——与真实编剧的约束一致
			VisualPromptEN: StyleAnchor(in.Style, in.Lang) + "，" + sun.AppearanceEN + "，" + Negative(in.Lang),
			NegativePrompt: Negative(in.Lang),
			Lines:          lines,
		})
	}
	return sb, nil
}

func titleOf(in Input) string {
	if in.Topic != "" {
		return in.Topic
	}
	return "未命名故事"
}

func orDefault(v, d string) string {
	if v == "" {
		return d
	}
	return v
}
