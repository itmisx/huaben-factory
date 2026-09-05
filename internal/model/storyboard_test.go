package model

import "testing"

// 磁盘上的旧故事分 appearance_cn / appearance_en 两个字段。
// 合并为单字段后必须仍能读出来——决策 D5 要求历史产物可直接打开。
func TestNormalize_旧字段回填(t *testing.T) {
	cases := []struct {
		name     string
		cn, en   string
		appear   string
		wantWhat string
	}{
		{"两个都有取 cn", "中文形象", "english look", "", "中文形象"},
		{"只有 en", "", "english look", "", "english look"},
		{"新字段已有则不动", "中文形象", "english look", "已存在的", "已存在的"},
		{"都为空", "", "", "", ""},
	}
	for _, c := range cases {
		sb := &Storyboard{Characters: []Character{{
			ID: "x", Name: "小甲", Appearance: c.appear,
			LegacyAppearanceCN: c.cn, LegacyAppearanceEN: c.en,
		}}}
		sb.Normalize()
		if got := sb.Characters[0].Appearance; got != c.wantWhat {
			t.Errorf("%s: Appearance = %q，期望 %q", c.name, got, c.wantWhat)
		}
	}
}

func TestNormalize_nil不panic(t *testing.T) {
	var sb *Storyboard
	sb.Normalize() // 故事尚无分镜时 Storyboard 为 nil，读取路径会直接调用
}
