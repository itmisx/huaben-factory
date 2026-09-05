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
	for _, style := range []string{model.StyleMono, model.StyleColor} {
		zh := StyleAnchor(style, model.PromptLangZH)
		en := StyleAnchor(style, model.PromptLangEN)
		if zh == en {
			t.Fatalf("风格 %s 的中英锚点相同，语言开关不起作用", style)
		}
		if strings.Contains(zh, "whiteboard doodle") {
			t.Errorf("中文档不应残留英文骨架词：%s", zh)
		}
		if !strings.Contains(zh, "白板") {
			t.Errorf("中文档应含白板骨架：%s", zh)
		}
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

// 默认画风为淡彩，且各处走同一个常量。
func TestDefaultStyle_为淡彩(t *testing.T) {
	if model.DefaultStyle != model.StyleColor {
		t.Errorf("默认画风 = %q，期望淡彩", model.DefaultStyle)
	}
	sb, err := (&Fake{}).GenerateStoryboard(t.Context(),
		Input{Topic: "光合作用", Lang: model.PromptLangEN})
	if err != nil {
		t.Fatal(err)
	}
	if sb.Style != model.DefaultStyle {
		t.Errorf("未指定风格时应取默认值，实得 %q", sb.Style)
	}
	if !strings.Contains(sb.Panels[0].VisualPromptEN, "color") {
		t.Error("默认档的提示词应含上色要求")
	}
}
