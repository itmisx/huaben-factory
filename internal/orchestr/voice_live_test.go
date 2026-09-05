package orchestr

import (
	"context"
	"os"
	"testing"

	"huaben-factory/internal/model"
	textprov "huaben-factory/internal/provider/text"
	ttsprov "huaben-factory/internal/provider/tts"
)

// 真实编剧 → 择音线索 → 自动配音色，看整条链路选出来的是否合理。
func TestAssignVoices_真实编剧线索(t *testing.T) {
	key := os.Getenv("HBF_TEST_DEEPSEEK_KEY")
	if key == "" {
		t.Skip("未设置 HBF_TEST_DEEPSEEK_KEY")
	}
	mdl := os.Getenv("HBF_TEST_DEEPSEEK_MODEL")
	if mdl == "" {
		mdl = "deepseek-chat"
	}
	sb, err := textprov.NewDeepSeek(key, "https://api.deepseek.com", mdl, 180, 8192).
		GenerateStoryboard(context.Background(), textprov.Input{
			Topic: "小蚂蚁和大象比力气", DurationTargetS: 24,
			AspectRatio: model.AspectLandscape, Style: model.StyleColor,
			Lang: model.PromptLangZH,
		})
	if err != nil {
		t.Fatalf("生成失败：%v", err)
	}
	assignVoices(sb, "zh_female_shaoergushi_uranus_bigtts")

	byID := map[string]ttsprov.VoiceInfo{}
	for _, v := range ttsprov.Catalog() {
		byID[v.ID] = v
	}
	for _, c := range sb.Characters {
		v := byID[c.VoiceID]
		t.Logf("%-8s 线索[%s/%s/%s] → %s（%s %s）",
			c.Name, c.Gender, c.Age, c.Persona, v.Name, v.Gender, v.Age)
		if c.Gender == "" || c.Age == "" || c.Persona == "" {
			t.Errorf("角色 %s 的择音线索不完整", c.Name)
		}
	}
}
