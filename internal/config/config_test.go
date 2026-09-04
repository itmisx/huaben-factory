package config

import (
	"testing"

	"huaben-factory/internal/store"
)

func TestSettings_默认值与覆盖(t *testing.T) {
	s := New(store.NewPathsAt(t.TempDir()))
	if err := s.Load(); err != nil {
		t.Fatal(err)
	}
	if s.Get(KeyImageBackend) != "seedream" {
		t.Errorf("默认图像后端 = %q", s.Get(KeyImageBackend))
	}
	if s.Int(KeyPanelWidth, 0) != 768 {
		t.Errorf("默认分镜宽度 = %d", s.Int(KeyPanelWidth, 0))
	}
	if err := s.Set(map[string]string{KeyPanelWidth: "1024"}); err != nil {
		t.Fatal(err)
	}
	if s.Int(KeyPanelWidth, 0) != 1024 {
		t.Error("覆盖未生效")
	}
}

func TestSettings_重启后保持(t *testing.T) {
	root := t.TempDir()
	s1 := New(store.NewPathsAt(root))
	s1.Load()
	s1.Set(map[string]string{KeyRenderFPS: "60"})

	s2 := New(store.NewPathsAt(root))
	if err := s2.Load(); err != nil {
		t.Fatal(err)
	}
	if s2.Int(KeyRenderFPS, 0) != 60 {
		t.Errorf("重启后 fps = %d，期望 60", s2.Int(KeyRenderFPS, 0))
	}
}

// 密钥不得混入 settings.json——那个文件没有 0600 保护，且可能被随手分享。
func TestSettings_密钥不落入settings文件(t *testing.T) {
	root := t.TempDir()
	paths := store.NewPathsAt(root)
	s := New(paths)
	s.Load()
	if err := s.Set(map[string]string{
		SecretDeepSeekKey: "sk-should-not-appear",
		KeyRenderFPS:      "30",
	}); err != nil {
		t.Skipf("钥匙串不可用且文件写入失败：%v", err)
	}
	var raw map[string]string
	if err := store.ReadJSON(paths.Settings(), &raw); err != nil {
		t.Fatal(err)
	}
	if v, ok := raw[SecretDeepSeekKey]; ok {
		t.Errorf("密钥泄漏进 settings.json：%q", v)
	}
}

func TestMask(t *testing.T) {
	cases := map[string]string{
		"":                  "",
		"short":             "****",
		"sk-1234567890abcd": "sk-1****abcd",
	}
	for in, want := range cases {
		if got := Mask(in); got != want {
			t.Errorf("Mask(%q) = %q，期望 %q", in, got, want)
		}
	}
}
