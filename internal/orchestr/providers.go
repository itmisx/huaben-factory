package orchestr

import (
	"context"

	"huaben-factory/internal/config"
	"huaben-factory/internal/ffbin"
	composerprov "huaben-factory/internal/provider/composer"
	imageprov "huaben-factory/internal/provider/image"
	textprov "huaben-factory/internal/provider/text"
	ttsprov "huaben-factory/internal/provider/tts"
)

// Ready 报告某条通道是否可用；不可用时 Reason 给出用户能直接照做的原因。
// 设置页与工作台据此把对应步骤置灰，而不是等到跑起来才失败。
type Ready struct {
	Text     bool     `json:"text"`
	Image    bool     `json:"image"`
	TTS      bool     `json:"tts"`
	Compose  bool     `json:"compose"`
	Warnings []string `json:"warnings"`
}

// BuildProviders 按当前配置装配 Provider 组。
//
// 缺凭据不是错误：对应通道退回 nil，由 Ready 告知前端哪一步不可用。
// 这样用户可以只配一半凭据就先跑剧本，符合 FR-8.10b 的降级要求。
func BuildProviders(ctx context.Context, cfg *config.Settings) (Providers, Ready) {
	return BuildProvidersWith(ctx, cfg, ffbin.Detect(ctx, cfg.Get(config.KeyFfmpegPath)))
}

// BuildProvidersWith 与 BuildProviders 相同，但 ffmpeg 探测结果由调用方给出。
//
// 探测要起两个子进程、各带 5 秒超时。设置页每次打开、每次保存、每次自检都会
// 装配一遍 Provider 组，若每次都现探，等于反复付这笔开销——而结果在 ffmpeg
// 路径没变时是恒定的。调用方持有缓存，这里只负责用。
func BuildProvidersWith(ctx context.Context, cfg *config.Settings, ff ffbin.Info) (Providers, Ready) {
	var p Providers
	var rd Ready
	warn := func(s string) { rd.Warnings = append(rd.Warnings, s) }

	// ── 文本 ──
	switch cfg.Get(config.KeyTextBackend) {
	case "fake":
		p.Text = textprov.NewFake()
		p.PromptLang = cfg.Get(config.KeyPromptLang)
		rd.Text = true
		warn("文本通道处于演示模式，产出为占位内容")
	case "deepseek":
		if k := cfg.Secret(config.SecretDeepSeekKey); k != "" {
			p.Text = textprov.NewDeepSeek(k,
				cfg.Get(config.KeyDeepSeekBaseURL),
				cfg.Get(config.KeyDeepSeekModel),
				cfg.Int(config.KeyDeepSeekTimeoutS, 180),
				cfg.Int(config.KeyDeepSeekMaxTokens, 8192))
			p.PromptLang = cfg.Get(config.KeyPromptLang)
			rd.Text = true
		} else {
			warn("未配置 DeepSeek API Key，剧本分镜不可用")
		}
	default:
		warn("未知的文本后端：" + cfg.Get(config.KeyTextBackend))
	}

	// ── 图像 ──
	switch cfg.Get(config.KeyImageBackend) {
	case "fake":
		p.Image = imageprov.NewFake()
		rd.Image = true
		warn("图像通道处于演示模式，产出为占位画面")
	case "seedream":
		if k := cfg.Secret(config.SecretArkKey); k != "" {
			p.Image = imageprov.NewSeedream(k,
				cfg.Get(config.KeySeedreamBaseURL),
				cfg.Get(config.KeySeedreamModel),
				cfg.Get(config.KeySeedreamImagePath))
			rd.Image = true
		} else {
			warn("未配置火山方舟 API Key，分镜绘制不可用")
		}
	default:
		warn("未知的图像后端：" + cfg.Get(config.KeyImageBackend))
	}

	// ── 语音 ──
	switch cfg.Get(config.KeyTTSEngine) {
	case "fake":
		p.TTS = ttsprov.NewFake()
		rd.TTS = true
		warn("语音通道处于演示模式，产出为静音占位音频")
	case "openspeech":
		if k := cfg.Secret(config.SecretOpenSpeech); k != "" {
			p.TTS = ttsprov.NewOpenSpeech(k,
				cfg.Get(config.KeyOpenSpeechURL),
				cfg.Get(config.KeyOpenSpeechResource))
			p.TTSVoice = cfg.Get(config.KeyOpenSpeechVoice)
			rd.TTS = true
		} else {
			warn("未配置豆包语音 API Key，语音合成不可用")
		}
	case "ark_realtime":
		// 网关密钥独立于方舟 API Key：方舟 Key 打这个网关会被拒（30070102）
		if k := cfg.Secret(config.SecretArkGateway); k != "" {
			p.TTS = ttsprov.NewArkRealtime(k,
				cfg.Get(config.KeyArkTTSURL),
				cfg.Get(config.KeyArkTTSModel))
			p.TTSVoice = cfg.Get(config.KeyArkTTSVoice)
			rd.TTS = true
		} else {
			warn("未配置边缘大模型网关访问密钥，语音合成不可用")
		}
	default:
		warn("未知的语音引擎：" + cfg.Get(config.KeyTTSEngine))
	}

	p.TTSSpeed = cfg.Float(config.KeyTTSSpeed, 1.0)
	p.Render = Render{
		PanelW:   cfg.Int(config.KeyPanelWidth, 2560),
		PanelH:   cfg.Int(config.KeyPanelHeight, 1440),
		VideoW:   cfg.Int(config.KeyVideoWidth, 1920),
		VideoH:   cfg.Int(config.KeyVideoHeight, 1080),
		FPS:      cfg.Int(config.KeyRenderFPS, 30),
		BurnSubs: cfg.Bool(config.KeyBurnSubtitle),
	}

	// ── 合成 ──
	if !ff.Found {
		warn("未找到 FFmpeg，成片合成不可用；其余步骤不受影响")
		return p, rd
	}
	p.FfprobePath = ff.FfprobePath // 时长以实测为准
	c, err := composerprov.NewFFmpeg(ff.FfmpegPath, ff.PickVideoEncoder())
	if err != nil {
		warn("合成器初始化失败：" + err.Error())
		return p, rd
	}
	p.Composer = c
	rd.Compose = true
	return p, rd
}
