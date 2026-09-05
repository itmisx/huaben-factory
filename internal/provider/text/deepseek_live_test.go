package text

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"huaben-factory/internal/model"
)

// 真实 API 测试。需要环境变量 HBF_TEST_DEEPSEEK_KEY，未设置则跳过。
// 不在常规 CI 中运行——它会产生真实的 token 消耗。
func TestDeepSeek_真实编剧(t *testing.T) {
	key := os.Getenv("HBF_TEST_DEEPSEEK_KEY")
	if key == "" {
		t.Skip("未设置 HBF_TEST_DEEPSEEK_KEY，跳过真实 API 测试")
	}
	mdl := os.Getenv("HBF_TEST_DEEPSEEK_MODEL")
	if mdl == "" {
		mdl = "deepseek-v4-flash"
	}
	d := NewDeepSeek(key, "https://api.deepseek.com", mdl, 180, 8192)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	sb, err := d.GenerateStoryboard(ctx, Input{
		Topic:           "用白板漫画讲清楚植物如何把阳光变成养分",
		DurationTargetS: 30, AspectRatio: model.AspectLandscape, Style: model.StyleMono,
	})
	if err != nil {
		t.Fatalf("编剧失败：%v", err)
	}

	t.Logf("标题：%s", sb.Title)
	t.Logf("角色 %d 个，分镜 %d 格，台词 %d 句",
		len(sb.Characters), len(sb.Panels), sb.LineCount())
	for _, c := range sb.Characters {
		t.Logf("  角色 %s(%s)：%s", c.Name, c.ID, c.AppearanceCN)
	}
	if len(sb.Panels) > 0 {
		p := sb.Panels[0]
		t.Logf("  首格 %s [%s] %s", p.PanelID, p.Scene, p.SceneDescCN)
		t.Logf("  提示词：%s", truncate(p.VisualPromptEN, 140))
		for _, l := range p.Lines {
			t.Logf("    <%s> %s", l.Speaker, l.Text)
		}
	}

	// 校验器已在 Provider 内部把关，这里复查几条硬要求
	if len(sb.Panels) < 3 {
		t.Errorf("30 秒应产出约 5 格，实际 %d", len(sb.Panels))
	}
	for _, p := range sb.Panels {
		if !strings.Contains(strings.ToLower(p.VisualPromptEN), "no text") {
			t.Errorf("%s 提示词缺少 no text", p.PanelID)
		}
		if !strings.HasPrefix(p.VisualPromptEN, "whiteboard doodle") {
			t.Errorf("%s 提示词未以风格锚点开头：%s", p.PanelID, truncate(p.VisualPromptEN, 60))
		}
	}
}

// 探针走只读的 /models，不消耗 token。
func TestDeepSeek_探针(t *testing.T) {
	key := os.Getenv("HBF_TEST_DEEPSEEK_KEY")
	if key == "" {
		t.Skip("未设置 HBF_TEST_DEEPSEEK_KEY")
	}
	base := os.Getenv("HBF_TEST_DEEPSEEK_BASE")
	if base == "" {
		base = "https://api.deepseek.com"
	}
	ctx := context.Background()

	if err := NewDeepSeek(key, base, "deepseek-chat", 30, 8192).Probe(ctx); err != nil {
		t.Errorf("有效凭据应探通：%v", err)
	}
	if err := NewDeepSeek("sk-obviously-wrong", base, "deepseek-chat", 30, 8192).Probe(ctx); err == nil {
		t.Error("无效凭据应探测失败")
	}
}

// 语言开关必须真的作用到产出上：字段名带 _en 是历史遗留，模型很容易被它带着
// 仍旧输出英文。这条实测就是为了确认提示词里那句「字段名不代表语言」有效。
func TestDeepSeek_中文提示词(t *testing.T) {
	key := os.Getenv("HBF_TEST_DEEPSEEK_KEY")
	if key == "" {
		t.Skip("未设置 HBF_TEST_DEEPSEEK_KEY")
	}
	base := os.Getenv("HBF_TEST_DEEPSEEK_BASE")
	if base == "" {
		base = "https://api.deepseek.com"
	}
	mdl := os.Getenv("HBF_TEST_DEEPSEEK_MODEL")
	if mdl == "" {
		mdl = "deepseek-chat"
	}

	sb, err := NewDeepSeek(key, base, mdl, 180, 8192).GenerateStoryboard(context.Background(), Input{
		Topic: "光合作用是怎么回事", DurationTargetS: 18,
		AspectRatio: model.AspectLandscape, Style: model.StyleColor,
		Lang: model.PromptLangZH,
	})
	if err != nil {
		t.Fatalf("生成失败：%v", err)
	}
	hasHan := func(s string) bool {
		for _, r := range s {
			if r >= 0x4E00 && r <= 0x9FFF {
				return true
			}
		}
		return false
	}
	for _, p := range sb.Panels {
		if !hasHan(p.VisualPromptEN) {
			t.Errorf("%s 的绘图提示词不含中文：%s", p.PanelID, p.VisualPromptEN)
		}
	}
	for _, c := range sb.Characters {
		if !hasHan(c.AppearanceEN) {
			t.Errorf("角色 %s 的形象锚点不含中文：%s", c.ID, c.AppearanceEN)
		}
	}
	if len(sb.Panels) > 0 {
		t.Logf("首格提示词：%s", sb.Panels[0].VisualPromptEN)
	}
	if len(sb.Characters) > 0 {
		t.Logf("首个角色锚点：%s", sb.Characters[0].AppearanceEN)
	}
}
