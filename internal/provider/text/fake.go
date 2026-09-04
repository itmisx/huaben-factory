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

const styleAnchor = "whiteboard doodle comic strip, black ink hand-drawn sketch on plain white background, " +
	"thin outline, simple cartoon shapes, no shading, no color, clean minimal board illustration"

const negative = "no text, no words, no letters, no watermark"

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
		Style:           orDefault(in.Style, model.StyleMono),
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
			VisualPromptEN: styleAnchor + ", " + sun.AppearanceEN + ", " + negative,
			NegativePrompt: negative,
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
