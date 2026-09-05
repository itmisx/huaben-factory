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
	mono := StyleAnchor(model.StyleMono)
	color := StyleAnchor(model.StyleColor)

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
	if StyleAnchor("something-else") != mono {
		t.Error("未知风格应退回黑白档")
	}
}

// 默认画风为淡彩，且各处走同一个常量。
func TestDefaultStyle_为淡彩(t *testing.T) {
	if model.DefaultStyle != model.StyleColor {
		t.Errorf("默认画风 = %q，期望淡彩", model.DefaultStyle)
	}
	sb, err := (&Fake{}).GenerateStoryboard(t.Context(), Input{Topic: "光合作用"})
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
