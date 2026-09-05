package services

import (
	"context"

	"github.com/wailsapp/wails/v3/pkg/application"

	"huaben-factory/internal/config"
	"huaben-factory/internal/model"
	"huaben-factory/internal/orchestr"
)

// ConfigService 是设置页的 API 面。
//
// 密钥永不回传明文：读取一律走 Mask()，前端拿到的是 "sk-1234…abcd" 形式。
// 掩码不可回写——保存时密钥字段留空即表示"保持原值"，要清除得显式调 ClearSecret。
type ConfigService struct {
	deps *Deps
}

func NewConfigService(d *Deps) *ConfigService { return &ConfigService{deps: d} }

// ServiceStartup 加载 settings.json。缺文件用默认值，不视为错误。
func (s *ConfigService) ServiceStartup(context.Context, application.ServiceOptions) error {
	return s.deps.Cfg.Load()
}

// SettingsView 一次性给出表单渲染所需的全部信息，避免前端多次往返。
type SettingsView struct {
	Fields        []config.Field    `json:"fields"`
	Values        map[string]string `json:"values"`
	SecretStorage string            `json:"secretStorage"`
	Ready         orchestr.Ready    `json:"ready"`
}

func (s *ConfigService) Load() SettingsView {
	ctx := context.Background()
	_, ready := orchestr.BuildProvidersWith(ctx, s.deps.Cfg, s.deps.FFInfo(ctx))
	return SettingsView{
		Fields:        config.Fields(),
		Values:        s.deps.Cfg.Masked(),
		SecretStorage: s.deps.Cfg.SecretStorage(),
		Ready:         ready,
	}
}

// StoryDefaults 供新建故事表单预填。
//
// 单独开一个方法而不是让前端从 Load() 里挑：Load 返回整张表单元数据加全部取值，
// 新建故事对话框只需要三个字段，没必要为此拉一遍设置页的全部内容。
func (s *ConfigService) StoryDefaults() config.StoryDefaults {
	return s.deps.Cfg.StoryDefaults()
}

// Save 写入配置并热替换 Provider 组，返回新的可用性。
func (s *ConfigService) Save(kv map[string]string) (orchestr.Ready, error) {
	// 取旧值要赶在 Set 之前
	oldFF := s.deps.FFPath()
	if err := s.deps.Cfg.Set(kv); err != nil {
		return orchestr.Ready{}, err
	}
	ctx := context.Background()
	// 改了 ffmpeg 路径就必须重探：缓存里存的是按旧路径得出的结论，
	// 继续用会让设置页显示「已就绪」而实际指向的是另一个（可能不存在的）文件
	ff := s.deps.FFInfo(ctx)
	if s.deps.FFPath() != oldFF {
		ff = s.deps.RefreshFF(ctx)
	}
	prov, ready := orchestr.BuildProvidersWith(ctx, s.deps.Cfg, ff)
	s.deps.Runner.SetProviders(prov)
	return ready, nil
}

func (s *ConfigService) ClearSecret(key string) error {
	if err := s.deps.Cfg.ClearSecret(key); err != nil {
		return err
	}
	ctx := context.Background()
	prov, _ := orchestr.BuildProvidersWith(ctx, s.deps.Cfg, s.deps.FFInfo(ctx))
	s.deps.Runner.SetProviders(prov)
	return nil
}

// TestResult 是连通性自检的结果。Code 供前端做针对性引导（如跳转控制台）。
type TestResult struct {
	Channel string `json:"channel"`
	OK      bool   `json:"ok"`
	Message string `json:"message"`
	Code    string `json:"code,omitempty"`
}

// prober 是各 Provider 自愿实现的探活能力。
// 探针一律选择不产生计费的调用（只读端点、或必被参数校验拒绝的请求）。
type prober interface {
	Probe(context.Context) error
}

// Test 按通道做连通性自检。channel ∈ text | image | tts | compose。
func (s *ConfigService) Test(ctx context.Context, channel string) TestResult {
	prov, ready := orchestr.BuildProvidersWith(ctx, s.deps.Cfg, s.deps.FFInfo(ctx))

	var target any
	var okWithoutProbe bool
	switch channel {
	case "text":
		target, okWithoutProbe = prov.Text, ready.Text
	case "image":
		target, okWithoutProbe = prov.Image, ready.Image
	case "tts":
		target, okWithoutProbe = prov.TTS, ready.TTS
	case "compose":
		// 合成器在装配时就已校验 ffmpeg 与中文字体，能构造出来即可用
		if ready.Compose {
			return TestResult{Channel: channel, OK: true, Message: "FFmpeg 与字体就绪"}
		}
		return TestResult{Channel: channel, OK: false, Message: "FFmpeg 不可用，成片合成不可用"}
	default:
		return TestResult{Channel: channel, OK: false, Message: "未知通道：" + channel}
	}

	if target == nil {
		return TestResult{Channel: channel, OK: false, Message: "该通道未配置凭据"}
	}
	p, ok := target.(prober)
	if !ok {
		// 演示模式的 fake 不联网，无需探活
		return TestResult{Channel: channel, OK: okWithoutProbe, Message: "演示模式，无需连通性检查"}
	}
	if err := p.Probe(ctx); err != nil {
		return TestResult{Channel: channel, OK: false,
			Message: err.Error(), Code: model.CodeOf(err)}
	}
	return TestResult{Channel: channel, OK: true, Message: "连通正常"}
}
