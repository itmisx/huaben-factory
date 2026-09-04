package config

import (
	"os"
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
	// 默认出图尺寸必须过 Seedream 5.0 的像素下限，否则开箱即被服务端拒绝
	const seedreamMinPixels = 3686400
	if px := s.Int(KeyPanelWidth, 0) * s.Int(KeyPanelHeight, 0); px < seedreamMinPixels {
		t.Errorf("默认出图 %d×%d = %d 像素，低于 Seedream 5.0 下限 %d",
			s.Int(KeyPanelWidth, 0), s.Int(KeyPanelHeight, 0), px, seedreamMinPixels)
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

// 系统钥匙串是机器全局命名空间，不随数据目录变化。
// 若测试走了钥匙串，跑一次 go test 就会把用户真实凭据覆盖成测试值。
func TestSecrets_测试环境不得触碰系统钥匙串(t *testing.T) {
	paths := store.NewPathsAt(t.TempDir())
	if paths.UsesSystemKeyring() {
		t.Fatal("NewPathsAt 构造的临时根目录不应使用系统钥匙串")
	}
	s := New(paths)
	if err := s.Set(map[string]string{SecretArkKey: "ark-isolated-probe"}); err != nil {
		t.Fatal(err)
	}
	if got := s.Secret(SecretArkKey); got != "ark-isolated-probe" {
		t.Errorf("隔离态下密钥读写失败：%q", got)
	}
	if s.SecretStorage() == "" {
		t.Error("存储方式应对 UI 可见")
	}
	// 值必须落在临时目录里，而不是钥匙串
	if _, err := os.Stat(paths.Secrets()); err != nil {
		t.Errorf("密钥应落盘到临时目录：%v", err)
	}
}
