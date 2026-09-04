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
	d := NewDeepSeek(key, "https://api.deepseek.com", mdl, 180)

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

	if err := NewDeepSeek(key, base, "deepseek-chat", 30).Probe(ctx); err != nil {
		t.Errorf("有效凭据应探通：%v", err)
	}
	if err := NewDeepSeek("sk-obviously-wrong", base, "deepseek-chat", 30).Probe(ctx); err == nil {
		t.Error("无效凭据应探测失败")
	}
}
