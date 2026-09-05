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

// settings.json 记录的是「用户改过什么」，不是默认值快照。
// 先前是全量落盘，导致首次保存就把当时的默认值冻结进文件，
// 之后再调整代码里的默认值，对既有安装完全无效。
func TestSet_只落盘非默认值(t *testing.T) {
	paths := store.NewPathsAt(t.TempDir())
	s := New(paths)
	if err := s.Load(); err != nil {
		t.Fatal(err)
	}
	def := defaults()

	// 改一项，另一项显式写成与默认相同的值
	if err := s.Set(map[string]string{
		KeyPanelWidth: "3200",
		KeyTTSEngine:  def[KeyTTSEngine],
	}); err != nil {
		t.Fatal(err)
	}

	var raw map[string]string
	if err := store.ReadJSON(paths.Settings(), &raw); err != nil {
		t.Fatal(err)
	}
	if raw[KeyPanelWidth] != "3200" {
		t.Errorf("改动过的项应落盘，实得 %q", raw[KeyPanelWidth])
	}
	if _, ok := raw[KeyTTSEngine]; ok {
		t.Error("与默认相同的项不应落盘，否则日后改默认值对既有安装无效")
	}
	if len(raw) != 1 {
		t.Errorf("只应落盘 1 项，实得 %d 项：%v", len(raw), raw)
	}
}

// 调整默认值后，未被用户改过的项必须跟着变。
func TestLoad_新默认值能到达既有安装(t *testing.T) {
	paths := store.NewPathsAt(t.TempDir())
	s := New(paths)
	if err := s.Load(); err != nil {
		t.Fatal(err)
	}
	if err := s.Set(map[string]string{KeyPanelWidth: "3200"}); err != nil {
		t.Fatal(err)
	}
	// 模拟一次版本升级：文件不动，重新按当前默认值加载
	s2 := New(paths)
	if err := s2.Load(); err != nil {
		t.Fatal(err)
	}
	if s2.Get(KeyPanelWidth) != "3200" {
		t.Error("用户改过的项应保留")
	}
	if s2.Get(KeyTTSEngine) != defaults()[KeyTTSEngine] {
		t.Errorf("未改过的项应取当前默认值，实得 %q", s2.Get(KeyTTSEngine))
	}
}

// 旧版本留下的配置项应当自然消失，而不是被每次保存重新写回。
func TestLoad_丢弃已废弃的配置项(t *testing.T) {
	paths := store.NewPathsAt(t.TempDir())
	if err := store.WriteJSON(paths.Settings(), map[string]string{
		"tts_voice":   "zh_female_kailangjiejie_moon_bigtts", // 已按引擎拆分，此键不再存在
		KeyPanelWidth: "3200",
	}); err != nil {
		t.Fatal(err)
	}
	s := New(paths)
	if err := s.Load(); err != nil {
		t.Fatal(err)
	}
	if s.Get("tts_voice") != "" {
		t.Error("已废弃的键不应被加载")
	}
	if s.Get(KeyPanelWidth) != "3200" {
		t.Error("仍然有效的键应保留")
	}
	// 保存后文件里也不该再有它
	if err := s.Set(map[string]string{KeyPanelWidth: "3200"}); err != nil {
		t.Fatal(err)
	}
	var raw map[string]string
	if err := store.ReadJSON(paths.Settings(), &raw); err != nil {
		t.Fatal(err)
	}
	if _, ok := raw["tts_voice"]; ok {
		t.Error("已废弃的键应在下次保存时消失")
	}
}
