package orchestr

import (
	"context"
	"strings"
	"testing"

	"huaben-factory/internal/config"
	"huaben-factory/internal/ffbin"
	"huaben-factory/internal/store"
)

func newCfg(t *testing.T, kv map[string]string) *config.Settings {
	t.Helper()
	c := config.New(store.NewPathsAt(t.TempDir()))
	if err := c.Load(); err != nil {
		t.Fatal(err)
	}
	if len(kv) > 0 {
		if err := c.Set(kv); err != nil {
			t.Fatal(err)
		}
	}
	return c
}

func TestBuildProviders_缺凭据时通道降级而非报错(t *testing.T) {
	cfg := newCfg(t, nil) // 默认配置，一把密钥都没有
	prov, ready := BuildProviders(context.Background(), cfg)

	if prov.Text != nil || ready.Text {
		t.Error("无 DeepSeek Key 时文本通道应不可用")
	}
	if prov.Image != nil || ready.Image {
		t.Error("无方舟 Key 时图像通道应不可用")
	}
	if prov.TTS != nil || ready.TTS {
		t.Error("无网关密钥时语音通道应不可用")
	}
	// 三条通道各留一条可执行的提示，用户才知道去配什么
	if len(ready.Warnings) < 3 {
		t.Errorf("应对每条不可用通道给出提示，实得 %d 条：%v", len(ready.Warnings), ready.Warnings)
	}
}

// 形态 B 的网关只认自己签发的访问密钥；方舟 API Key 打过去返回 30070102。
// 这条曾经被误设计成「两者共用一把」，用类型之外的方式钉住。
func TestBuildProviders_语音不复用方舟生图密钥(t *testing.T) {
	cfg := newCfg(t, map[string]string{
		config.SecretArkKey: "ark-fake-image-key",
		config.KeyTTSEngine: "ark_realtime",
	})
	prov, ready := BuildProviders(context.Background(), cfg)

	if !ready.Image {
		t.Fatal("配了方舟 Key，图像通道应可用")
	}
	if prov.TTS != nil || ready.TTS {
		t.Error("方舟 Key 不得被当作语音网关密钥")
	}
	var hinted bool
	for _, w := range ready.Warnings {
		if strings.Contains(w, "网关") {
			hinted = true
		}
	}
	if !hinted {
		t.Errorf("应提示缺的是网关密钥而非方舟 Key：%v", ready.Warnings)
	}
}

func TestBuildProviders_演示模式无需凭据(t *testing.T) {
	cfg := newCfg(t, map[string]string{
		config.KeyTextBackend:  "fake",
		config.KeyImageBackend: "fake",
		config.KeyTTSEngine:    "fake",
	})
	_, ready := BuildProviders(context.Background(), cfg)

	if !ready.Text || !ready.Image || !ready.TTS {
		t.Fatalf("演示模式三条通道都应可用：%+v", ready)
	}
	// 演示模式必须被明确告知，否则用户会把占位产物当成真结果
	if len(ready.Warnings) < 3 {
		t.Errorf("每条演示通道都应有提示：%v", ready.Warnings)
	}
}

// 豆包语音（openspeech）与方舟生图、方舟网关三者的凭据互不相通。
// 默认引擎是 openspeech，配了别家的 Key 也不该让语音通道变可用。
func TestBuildProviders_豆包语音凭据独立(t *testing.T) {
	cfg := newCfg(t, map[string]string{
		config.SecretArkKey:     "ark-image-key",
		config.SecretArkGateway: "gw-key",
	})
	prov, ready := BuildProviders(context.Background(), cfg)
	if prov.TTS != nil || ready.TTS {
		t.Error("默认引擎为 openspeech 时，方舟系的密钥不得让语音通道可用")
	}

	cfg2 := newCfg(t, map[string]string{config.SecretOpenSpeech: "os-key"})
	prov2, ready2 := BuildProviders(context.Background(), cfg2)
	if prov2.TTS == nil || !ready2.TTS {
		t.Fatal("配了豆包语音 Key，语音通道应可用")
	}
	if got := prov2.TTS.ID(); got != "openspeech" {
		t.Errorf("默认语音引擎应为 openspeech，实得 %q", got)
	}
}

// 说话人标识不是音色标识：角色未绑定音色时必须退回配置的默认音色，
// 否则会把 "narrator" 当成音色 ID 发给服务端。
func TestBuildProviders_默认音色按引擎取值(t *testing.T) {
	os := newCfg(t, map[string]string{
		config.KeyTTSEngine:       "openspeech",
		config.SecretOpenSpeech:   "os-key",
		config.KeyOpenSpeechVoice: "zh_female_vv_uranus_bigtts",
		config.KeyArkTTSVoice:     "zh_female_kailangjiejie_moon_bigtts",
		config.KeyTTSSpeed:        "1.25",
	})
	p, _ := BuildProviders(context.Background(), os)
	if p.TTSVoice != "zh_female_vv_uranus_bigtts" {
		t.Errorf("openspeech 应取自己的音色键，实得 %q", p.TTSVoice)
	}
	if p.TTSSpeed != 1.25 {
		t.Errorf("语速应来自配置，实得 %v", p.TTSSpeed)
	}

	ark := newCfg(t, map[string]string{
		config.KeyTTSEngine:       "ark_realtime",
		config.SecretArkGateway:   "gw-key",
		config.KeyOpenSpeechVoice: "zh_female_vv_uranus_bigtts",
		config.KeyArkTTSVoice:     "zh_female_kailangjiejie_moon_bigtts",
	})
	p2, _ := BuildProviders(context.Background(), ark)
	if p2.TTSVoice != "zh_female_kailangjiejie_moon_bigtts" {
		t.Errorf("ark_realtime 应取自己的音色键，实得 %q", p2.TTSVoice)
	}
}

// 出图与成片的尺寸必须来自配置。曾经写死在阶段函数里：出图固定 768×576，
// 而 Seedream 5.0 有 ≥3,686,400 像素的下限，于是设置页配得再对，每一格
// 仍会被服务端以 "image size must be at least 3686400 pixels" 拒绝。
func TestBuildProviders_渲染参数来自配置(t *testing.T) {
	cfg := newCfg(t, map[string]string{
		config.KeyPanelWidth:   "3200",
		config.KeyPanelHeight:  "1800",
		config.KeyVideoWidth:   "1280",
		config.KeyVideoHeight:  "720",
		config.KeyRenderFPS:    "24",
		config.KeyBurnSubtitle: "false",
	})
	p, _ := BuildProviders(context.Background(), cfg)
	got := p.Render
	want := Render{PanelW: 3200, PanelH: 1800, VideoW: 1280, VideoH: 720, FPS: 24, BurnSubs: false}
	if got != want {
		t.Errorf("渲染参数 = %+v，期望 %+v", got, want)
	}
}

// 默认配置下的出图尺寸必须过 Seedream 5.0 的像素下限，否则开箱即每格失败。
func TestBuildProviders_默认出图尺寸过像素下限(t *testing.T) {
	cfg := newCfg(t, nil)
	p, _ := BuildProviders(context.Background(), cfg)
	const min = 3686400
	if px := p.Render.PanelW * p.Render.PanelH; px < min {
		t.Errorf("默认出图 %d×%d = %d 像素，低于下限 %d",
			p.Render.PanelW, p.Render.PanelH, px, min)
	}
}

// BuildProvidersWith 必须采信调用方给的探测结果，不能自己再探一遍。
// 这条钉住的是「设置页读缓存」那条路：若这里偷偷重探，缓存就形同虚设，
// Windows 上每开一次设置页仍会多起两个 ffmpeg 进程。
func TestBuildProvidersWith_采信传入的探测结果(t *testing.T) {
	cfg := newCfg(t, nil)

	// 本机确实有 ffmpeg，但这里声称没有——若实现自己重探，Compose 会变成 true
	_, rd := BuildProvidersWith(context.Background(), cfg, ffbin.Info{Found: false})
	if rd.Compose {
		t.Error("传入 Found=false 仍报告合成可用，说明内部重新探测了")
	}

	// 反过来：给一个假的可用结果，也应当被采信到 FfprobePath 上
	fake := ffbin.Info{Found: true, FfmpegPath: "/nowhere/ffmpeg", FfprobePath: "/nowhere/ffprobe"}
	p, _ := BuildProvidersWith(context.Background(), cfg, fake)
	if p.FfprobePath != fake.FfprobePath {
		t.Errorf("FfprobePath = %q，期望采信传入的 %q", p.FfprobePath, fake.FfprobePath)
	}
}

// 默认配置装配出来的文本 Provider 必须不限输出上限。
//
// 这条守的是 settings.go 的默认值与 providers.go 的兜底值两处同时不被改回去。
// 曾经默认是 8192，而 DeepSeek 的 max_tokens 是「思考 + 正文」共用的：
// 正文只用了约 3000 token 也照样被判 finish_reason=length，因为预算被思考吃光了。
func TestBuildProviders_默认不限输出上限(t *testing.T) {
	cfg := newCfg(t, map[string]string{
		config.SecretDeepSeekKey: "sk-test",
	})
	if got := cfg.Int(config.KeyDeepSeekMaxTokens, -1); got != 0 {
		t.Errorf("默认 max_tokens = %d，期望 0（不限制）", got)
	}
}
