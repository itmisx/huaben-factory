package text

import (
	"context"
	"fmt"
	"strings"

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

// 风格锚点分三档，逐格复用同一段以保证跨格风格一致。
//
// 前两档共享「白板 + 黑色墨线 + 纯白底 + 细线 + 简形」的骨架，差别只在上色：
// 黑白档显式写 no color，淡彩档改为少量平涂色块并禁止渐变——若不显式禁止，
// 模型容易滑向写实插画，与白板手绘的观感冲突。
//
// 第三档 StyleFull 是另一个画种，**刻意不共享白板骨架**。白板两档整幅接近纯白，
// 发到手机端短视频平台后，叠在画面右侧那排白色的点赞/评论图标会与背景糊成一片，
// 看不清。所以全彩档的锚点里「背景整幅铺满颜色」是硬要求，不是风格偏好——
// 少了它，模型仍会习惯性留白底，这一档就白加了。
const anchorBaseEN = "whiteboard doodle comic strip, black ink hand-drawn sketch on plain white background, " +
	"thin outline, simple cartoon shapes, "

const anchorBaseZH = "白板手绘漫画分镜，纯白背景上的黑色墨线手绘草图，细线条，简单卡通造型，"

const (
	anchorMonoEN  = anchorBaseEN + "no shading, no color, clean minimal board illustration"
	anchorColorEN = anchorBaseEN + "soft flat pastel color fills on key objects only, " +
		"limited palette, no gradients, no shading, clean minimal board illustration"

	anchorMonoZH  = anchorBaseZH + "不上色，无阴影，干净简洁的白板插画"
	anchorColorZH = anchorBaseZH + "仅给关键物体平涂少量淡彩，配色克制，无渐变，无阴影，干净简洁的白板插画"

	anchorFullEN = "full-color illustrated comic panel, flat vector illustration, " +
		"bold clean outlines, rich saturated colors, " +
		"fully painted colored background filling the entire frame, no white background, " +
		"simple soft shading, modern editorial illustration"
	anchorFullZH = "全彩插画漫画分镜，扁平矢量插画风，描边干净利落，配色饱和鲜明，" +
		"背景整幅铺满颜色、不留白底，简单柔和的明暗，现代编辑插画风"
)

// 画面内禁止出现文字：白板漫画的文字全部由字幕层呈现。
const (
	negativeEN = "no text, no words, no letters, no watermark"
	negativeZH = "画面内不要出现任何文字、字母或水印"
)

// StyleAnchor 返回该风格档、该语言的锚点。
// 未知取值一律退回「英文 + 黑白」——那是唯一被实跑验证过的组合，宁可保守。
func StyleAnchor(style, lang string) string {
	zh := lang == model.PromptLangZH
	switch style {
	case model.StyleFull:
		if zh {
			return anchorFullZH
		}
		return anchorFullEN
	case model.StyleColor:
		if zh {
			return anchorColorZH
		}
		return anchorColorEN
	default:
		if zh {
			return anchorMonoZH
		}
		return anchorMonoEN
	}
}

// Negative 返回该语言的否定串。
func Negative(lang string) string {
	if lang == model.PromptLangZH {
		return negativeZH
	}
	return negativeEN
}

// ComposePrompt 把「这一格独有的画面描述」拼成完整的绘图提示词。
//
// 风格锚点、角色形象、否定串以前是要求模型逐格一字不改地抄写的，并靠两条
// strings.Contains 校验兜底。那两条校验极脆——模型改一个标点或词序就判违规，
// 而校验是全或无：一格不合规，整份（含已正确的其余各格）全部丢弃重新生成。
// 「编剧特别慢」的主因正是这种整份重来，一次误判就是三倍时长。
//
// 改由代码拼装后，两条校验可以整条删除：它们由代码保证，不再是模型的责任。
// 实测模型本来也常漏抄（某故事的角色形象只出现在 5 格里的 2 格），
// 代码注入反而让跨格形象一致性从「看模型自觉」变成字节级保证。
//
// 落盘的仍是完整提示词，因此出图阶段、单格重绘的提示词预填、
// 以及前端靠 appearance 子串判定角色出场的逻辑全都不用改。
func ComposePrompt(style, lang string, cast []model.Character, core string) string {
	var b strings.Builder
	b.WriteString(StyleAnchor(style, lang))
	for _, c := range cast {
		if c.Appearance == "" {
			continue
		}
		// 模型偶尔会自己在 core 里描述外观，重复注入没有意义
		if strings.Contains(core, c.Appearance) {
			continue
		}
		b.WriteString(" ")
		b.WriteString(c.Name)
		b.WriteString("的形象：")
		b.WriteString(c.Appearance)
		b.WriteString("。")
	}
	if core != "" {
		b.WriteString(" ")
		b.WriteString(core)
	}
	b.WriteString(" ")
	b.WriteString(Negative(lang))
	return b.String()
}

func (f *Fake) GenerateStoryboard(ctx context.Context, in Input) (*model.Storyboard, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// 画风与语言在这里归一化一次，之后一路用同一个值。
	//
	// 先前只有 Storyboard.Style 走了 orDefault，提示词却直接读原始的 in.Style：
	// 未指定画风时，故事板记的是默认档，每一格的锚点却是黑白档——两者说的不是
	// 同一件事，而界面只显示前者，对不上的地方要等出图才看得见。
	in.Style = orDefault(in.Style, model.DefaultStyle)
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
		Appearance: "微笑的太阳，戴墨镜，白板简笔画风",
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
			// 与真实编剧走同一条拼装逻辑，冒烟链路才有意义
			VisualPromptEN: ComposePrompt(in.Style, in.Lang, []model.Character{sun},
				fmt.Sprintf("第 %d 格的画面。", i+1)),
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

// SelectVoices 恒不作为：演示模式不联网，音色一律交给本地规则匹配。
//
// 返回 nil 而不是随手编一份映射，是为了让 make demo 走的正是「模型不可用时」
// 那条兜底路径——它才是最需要保证跑得通的一条。
func (f *Fake) SelectVoices(context.Context, []model.Character, []VoiceOption) (map[string]string, error) {
	return nil, nil
}
