package config

import (
	"testing"

	"huaben-factory/internal/model"
	"huaben-factory/internal/store"
)

// newTestSettings 建一个用隔离根目录的配置（不碰真实钥匙串与真实配置文件）。
func newTestSettings(t *testing.T) *Settings {
	t.Helper()
	c := New(store.NewPathsAt(t.TempDir()))
	if err := c.Load(); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestStoryDefaults_读取配置(t *testing.T) {
	c := newTestSettings(t)
	if err := c.Set(map[string]string{
		KeyDefaultAspect:    model.AspectPortrait,
		KeyDefaultStyle:     model.StyleMono,
		KeyDefaultDurationS: "30",
	}); err != nil {
		t.Fatal(err)
	}
	got := c.StoryDefaults()
	if got.AspectRatio != model.AspectPortrait || got.Style != model.StyleMono || got.DurationS != 30 {
		t.Errorf("StoryDefaults = %+v，未按配置返回", got)
	}
}

// 配置文件是可以手工编辑的，非法值不能一路带进故事——
// 一个画幅写成 "4:3" 的故事会让出图尺寸算不出来。
func TestStoryDefaults_非法值退回内置默认(t *testing.T) {
	c := newTestSettings(t)
	// 绕过 Set 的校验，直接塞进内部取值表模拟手改坏的配置文件
	c.values[KeyDefaultAspect] = "4:3"
	c.values[KeyDefaultStyle] = "van_gogh"
	c.values[KeyDefaultDurationS] = "99999"

	got := c.StoryDefaults()
	if got.AspectRatio != model.AspectLandscape {
		t.Errorf("画幅 = %q，非法值应退回 %q", got.AspectRatio, model.AspectLandscape)
	}
	if got.Style != model.DefaultStyle {
		t.Errorf("画风 = %q，非法值应退回 %q", got.Style, model.DefaultStyle)
	}
	if got.DurationS != 60 {
		t.Errorf("时长 = %d，超范围应退回 60", got.DurationS)
	}
}
