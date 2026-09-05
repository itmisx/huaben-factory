package text

import (
	"strings"
	"testing"

	"huaben-factory/internal/model"
)

// 锚点被要求逐格一字不改地复用，因此它必须随风格变化。
// 先前只有一份写死 "no color" 的锚点：选了淡彩档，用户提示词里那句
// 「可加淡彩」会被锚点直接压过去，淡彩档形同虚设。
func TestStyleAnchor_两档必须真的不同(t *testing.T) {
	mono := StyleAnchor(model.StyleMono, model.PromptLangEN)
	color := StyleAnchor(model.StyleColor, model.PromptLangEN)

	if mono == color {
		t.Fatal("两档锚点相同，风格选择不会产生任何效果")
	}
	if !strings.Contains(mono, "no color") {
		t.Error("黑白档必须显式禁止上色")
	}
	if strings.Contains(color, "no color") {
		t.Error("淡彩档不得包含 no color，否则与自身诉求矛盾")
	}
	if !strings.Contains(color, "color") {
		t.Error("淡彩档应当明确要求上色")
	}
	// 两档共享白板骨架，否则换个风格连画种都变了
	for _, kw := range []string{"whiteboard doodle", "black ink", "plain white background"} {
		if !strings.Contains(mono, kw) || !strings.Contains(color, kw) {
			t.Errorf("两档都应保留白板骨架关键词 %q", kw)
		}
	}
	// 未知取值保守退回黑白
	if StyleAnchor("something-else", model.PromptLangEN) != mono {
		t.Error("未知风格应退回黑白档")
	}
}

// 提示词语言必须真的切换，且切换后不残留另一语言的骨架词。
// 英文原是本地 SDXL 的硬约束（CLIP 只认英文），本项目不用本地模型，
// Seedream 官方明确支持中英文，中文让审阅界面可读。
func TestStyleAnchor_中英两档(t *testing.T) {
	for _, style := range []string{model.StyleMono, model.StyleColor, model.StyleFull} {
		zh := StyleAnchor(style, model.PromptLangZH)
		en := StyleAnchor(style, model.PromptLangEN)
		if zh == en {
			t.Fatalf("风格 %s 的中英锚点相同，语言开关不起作用", style)
		}
		// 中文档不得残留英文词。全彩档的英文骨架词与白板不同，各查各的。
		for _, latin := range []string{"whiteboard doodle", "flat vector illustration"} {
			if strings.Contains(zh, latin) {
				t.Errorf("风格 %s 的中文档残留英文骨架词 %q：%s", style, latin, zh)
			}
		}
	}
	// 白板两档必须保留白板骨架；全彩档必须不含——它是另一个画种，
	// 混进「白板」会让模型仍旧留白底，而白底正是这一档要解决的问题。
	for _, style := range []string{model.StyleMono, model.StyleColor} {
		if !strings.Contains(StyleAnchor(style, model.PromptLangZH), "白板") {
			t.Errorf("风格 %s 的中文档应含白板骨架", style)
		}
	}
	if strings.Contains(StyleAnchor(model.StyleFull, model.PromptLangZH), "白板") {
		t.Error("全彩档不应含白板骨架")
	}
	// 中文档的淡彩仍要与黑白档实质不同
	if StyleAnchor(model.StyleMono, model.PromptLangZH) == StyleAnchor(model.StyleColor, model.PromptLangZH) {
		t.Error("中文档的两个风格锚点相同")
	}
	// 未知语言保守退回英文——那是唯一被实跑验证过的组合
	if StyleAnchor(model.StyleMono, "fr") != StyleAnchor(model.StyleMono, model.PromptLangEN) {
		t.Error("未知语言应退回英文档")
	}
}

func TestNegative_随语言切换(t *testing.T) {
	if Negative(model.PromptLangZH) == Negative(model.PromptLangEN) {
		t.Fatal("中英否定串相同")
	}
	if !strings.Contains(Negative(model.PromptLangZH), "文字") {
		t.Error("中文否定串应含「文字」——校验器正是按它判定")
	}
	if !strings.Contains(Negative(model.PromptLangEN), "no text") {
		t.Error("英文否定串应含 no text")
	}
}

// 默认画风为全彩，且各处走同一个常量。
//
// 改成全彩是因为白板的纯白底在手机端短视频平台上，会让叠在画面右侧那排
// 白色的点赞、评论图标糊成一片。默认档直接决定「不特意设置时产出什么」，
// 所以它归属于这个可用性问题，而不是审美偏好。
func TestDefaultStyle_为全彩(t *testing.T) {
	if model.DefaultStyle != model.StyleFull {
		t.Errorf("默认画风 = %q，期望全彩", model.DefaultStyle)
	}
	sb, err := (&Fake{}).GenerateStoryboard(t.Context(),
		Input{Topic: "光合作用", Lang: model.PromptLangEN})
	if err != nil {
		t.Fatal(err)
	}
	if sb.Style != model.DefaultStyle {
		t.Errorf("未指定风格时应取默认值，实得 %q", sb.Style)
	}
	// 不只查有没有 color——白板淡彩档同样含 color。查全彩档独有的那一条，
	// 否则默认值悄悄退回淡彩时这条测试照样绿。
	if !strings.Contains(sb.Panels[0].VisualPromptEN, "no white background") {
		t.Errorf("默认档的提示词应带上全彩档的铺满背景要求：%s", sb.Panels[0].VisualPromptEN)
	}
}

// 全彩档存在的理由是「白底在手机上会让平台叠的点赞、评论图标看不清」。
// 因此「背景铺满颜色、不留白底」是这一档的硬要求，不是风格偏好——
// 少了这句，模型仍会习惯性留白底，这一档就白加了。
func TestStyleAnchor_全彩档必须明确要求铺满背景(t *testing.T) {
	zh := StyleAnchor(model.StyleFull, model.PromptLangZH)
	en := StyleAnchor(model.StyleFull, model.PromptLangEN)

	for _, kw := range []string{"铺满", "不留白底"} {
		if !strings.Contains(zh, kw) {
			t.Errorf("中文全彩锚点应含 %q：%s", kw, zh)
		}
	}
	for _, kw := range []string{"filling the entire frame", "no white background"} {
		if !strings.Contains(en, kw) {
			t.Errorf("英文全彩锚点应含 %q：%s", kw, en)
		}
	}
	// 三档两两互不相同，否则选了等于没选
	all := map[string]string{
		model.StyleMono:  StyleAnchor(model.StyleMono, model.PromptLangEN),
		model.StyleColor: StyleAnchor(model.StyleColor, model.PromptLangEN),
		model.StyleFull:  en,
	}
	seen := map[string]string{}
	for style, anchor := range all {
		if prev, dup := seen[anchor]; dup {
			t.Errorf("风格 %s 与 %s 的锚点相同", style, prev)
		}
		seen[anchor] = style
	}
}

// 故事板记录的画风，必须与每一格提示词里的锚点是同一档。
//
// 先前只有 Storyboard.Style 走了 orDefault 兜默认值，提示词却直接读原始的
// in.Style：不指定画风时，故事板写着默认档、每一格的锚点却是黑白档。界面只显示
// 前者，对不上的地方要等出图才看得见，而那时用户会以为是模型没听话。
//
// 上一版测试查的是 Contains(prompt, "color")——黑白锚点里的 "no color" 正好含
// 这个子串，于是它一路空转通过。断言要挑各档独有的词。
func TestGenerateStoryboard_记录的画风与锚点一致(t *testing.T) {
	marker := map[string]string{
		model.StyleFull:  "no white background",
		model.StyleColor: "pastel color fills",
		model.StyleMono:  "no color",
	}

	// "" 代表调用方没指定，应当落到 DefaultStyle
	for _, in := range []string{"", model.StyleFull, model.StyleColor, model.StyleMono} {
		sb, err := (&Fake{}).GenerateStoryboard(t.Context(),
			Input{Topic: "光合作用", Lang: model.PromptLangEN, Style: in})
		if err != nil {
			t.Fatal(err)
		}
		want := in
		if want == "" {
			want = model.DefaultStyle
		}
		if sb.Style != want {
			t.Errorf("入参 %q：故事板记录 %q，期望 %q", in, sb.Style, want)
			continue
		}
		kw := marker[sb.Style]
		if !strings.Contains(sb.Panels[0].VisualPromptEN, kw) {
			t.Errorf("入参 %q：故事板记录 %q，但提示词里没有该档的 %q\n%s",
				in, sb.Style, kw, sb.Panels[0].VisualPromptEN)
		}
		// 反向也要查：不能混进别档的独有词
		for style, other := range marker {
			if style == sb.Style || other == "no color" {
				continue // no color 是 "color" 的子串关系，单独判过了
			}
			if strings.Contains(sb.Panels[0].VisualPromptEN, other) {
				t.Errorf("入参 %q：%q 档的提示词里混进了 %q 档的 %q", in, sb.Style, style, other)
			}
		}
	}
}
