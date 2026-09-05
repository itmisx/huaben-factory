// Package config 管理配置与密钥。
//
// 分两处存：非密钥进 settings.json；密钥进系统钥匙串，
// 钥匙串不可用时降级为 0600 权限的本地文件并在 UI 标注。
package config

import (
	"strconv"
	"sync"

	"huaben-factory/internal/model"
	"huaben-factory/internal/store"
)

// 配置键。集中定义避免各处硬编码字符串。
const (
	KeyTextBackend   = "text_backend"
	KeyDeepSeekModel = "deepseek_model"
	// 新故事的默认参数。放在配置里而不是写死：画幅、画风、时长是一整个剧集
	// 通常保持一致的东西，每新建一话都重选一遍纯属重复劳动。
	KeyDefaultAspect    = "default_aspect_ratio"
	KeyDefaultStyle     = "default_style"
	KeyDefaultDurationS = "default_duration_s"

	KeyDeepSeekBaseURL   = "deepseek_base_url"
	KeyDeepSeekTimeoutS  = "deepseek_timeout_s"
	KeyDeepSeekMaxTokens = "deepseek_max_tokens"
	KeyPromptLang        = "prompt_lang"

	KeyImageBackend      = "image_backend"
	KeySeedreamModel     = "seedream_model"
	KeySeedreamBaseURL   = "seedream_base_url"
	KeySeedreamImagePath = "seedream_image_path"
	KeyPanelWidth        = "panel_width"
	KeyPanelHeight       = "panel_height"

	KeyTTSEngine = "tts_engine"
	KeyTTSSpeed  = "tts_speed"

	// 音色按引擎分键：两家的音色 ID 空间互不通用（openspeech 是 *_uranus_bigtts，
	// 方舟网关是 *_moon_bigtts）。共用一个键，切换引擎后会留下一个必然失败的音色 ID。
	KeyOpenSpeechVoice = "openspeech_voice"
	KeyArkTTSVoice     = "ark_tts_voice"
	KeyLocalTTSURL     = "local_tts_base_url" // 预留：本地 TTS 后端尚未实现，故不在表单中出现
	KeyArkTTSURL       = "ark_tts_base_url"
	KeyArkTTSModel     = "ark_tts_model"

	KeyOpenSpeechURL      = "openspeech_base_url"
	KeyOpenSpeechResource = "openspeech_resource_id"

	KeyFfmpegPath   = "ffmpeg_path"
	KeyBurnSubtitle = "burn_subtitles"
	KeyRenderFPS    = "render_fps"
	KeyVideoWidth   = "video_width"
	KeyVideoHeight  = "video_height"

	KeyImageConcurrency = "image_concurrency"
	KeyTTSConcurrency   = "tts_concurrency"
)

// 密钥键。这些值不进 settings.json。
const (
	SecretDeepSeekKey = "deepseek_api_key"
	SecretArkKey      = "ark_api_key"        // 仅生图（ark.cn-beijing.volces.com）
	SecretArkGateway  = "ark_gateway_key"    // 方舟边缘网关语音，需在网关控制台单独签发并绑定模型
	SecretOpenSpeech  = "openspeech_api_key" // 豆包语音控制台 > API Key 管理，单独一把
)

// Field 是配置项的元数据，前端据此动态渲染表单，
// 避免前后端两处维护同一份表单结构。
type Field struct {
	Key     string   `json:"key"`
	Group   string   `json:"group"`
	Label   string   `json:"label"`
	Type    string   `json:"type"` // str | int | select | secret
	Options []string `json:"options,omitempty"`
	// OptionLabels 是 Options 的显示名，按下标一一对应，可为空（空则直接显示取值）。
	// 像 whiteboard_color 这种取值，故事表单里一直显示「白板淡彩」，
	// 设置页却露出原始串，同一个东西两种说法。
	OptionLabels []string            `json:"optionLabels,omitempty"`
	Help         string              `json:"help,omitempty"`
	Min          int                 `json:"min,omitempty"`
	Max          int                 `json:"max,omitempty"`
	ShowWhen     map[string][]string `json:"showWhen,omitempty"`
}

// Fields 是全部可配项。分组与设计稿的设置页 Tab 对应。
func Fields() []Field {
	return []Field{
		// ── 基础：新建故事时的默认值 ──
		{Key: KeyDefaultAspect, Group: "基础", Label: "默认画幅", Type: "select",
			Options:      []string{model.AspectLandscape, model.AspectPortrait},
			OptionLabels: []string{"16:9 横屏", "9:16 竖屏"},
			Help:         "新建故事时预选的画幅。改动只影响此后新建的故事，不动已有的"},
		{Key: KeyDefaultStyle, Group: "基础", Label: "默认画风", Type: "select",
			Options:      []string{model.StyleFull, model.StyleColor, model.StyleMono},
			OptionLabels: []string{"全彩插画", "白板淡彩", "白板黑白"},
			Help: "默认全彩：整幅铺满颜色的插画。白板两档是纯白底的手绘线稿，" +
				"淡彩额外给关键物体平涂少量颜色——但发手机端短视频时，白底会让平台叠上去的点赞、评论图标看不清"},
		{Key: KeyDefaultDurationS, Group: "基础", Label: "默认目标时长（秒）", Type: "int",
			Min: model.MinDurationS, Max: model.MaxDurationS,
			Help: "格数 = 时长 ÷ 6，全部格子在一次调用里产出，所以上限不高"},

		// ── 文本 ──
		{Key: KeyTextBackend, Group: "文本", Label: "文本后端", Type: "select",
			Options: []string{"deepseek", "fake"},
			Help:    "deepseek=真实编剧（需 Key）；fake=占位分镜，仅用于冒烟"},
		{Key: SecretDeepSeekKey, Group: "文本", Label: "DeepSeek API Key", Type: "secret",
			Help:     "只写不回显。留空提交=保持原值",
			ShowWhen: map[string][]string{KeyTextBackend: {"deepseek"}}},
		{Key: KeyDeepSeekModel, Group: "文本", Label: "模型", Type: "str",
			ShowWhen: map[string][]string{KeyTextBackend: {"deepseek"}}},
		{Key: KeyDeepSeekBaseURL, Group: "文本", Label: "接入地址", Type: "str",
			ShowWhen: map[string][]string{KeyTextBackend: {"deepseek"}}},
		{Key: KeyDeepSeekTimeoutS, Group: "文本", Label: "请求超时（秒）", Type: "int", Min: 30, Max: 1200,
			Help: "单次请求的等待上限。剧本分镜是整条流水线里最慢的一步，" +
				"思考型模型出一份十几格的分镜可能要好几分钟；调小容易在正常出稿时误杀",
			ShowWhen: map[string][]string{KeyTextBackend: {"deepseek"}}},
		{Key: KeyDeepSeekMaxTokens, Group: "文本", Label: "输出上限（tokens）", Type: "int",
			Min: 0, Max: 32768,
			ShowWhen: map[string][]string{KeyTextBackend: {"deepseek"}},
			Help: "0（默认）表示不发送该参数，由服务端决定。注意这个上限是「思考 + 正文」" +
				"共用的：模型默认开思考，其消耗不可预测，填一个具体值等于在赌思考长度。" +
				"仅在对接第三方端点或需要控成本时才填"},

		// ── 图像 ──
		{Key: KeyPromptLang, Group: "文本", Label: "提示词语言", Type: "select",
			Options: []string{"zh", "en"},
			Help: "绘图提示词与角色形象锚点用哪种语言。Seedream 官方明确支持中英文；" +
				"英文原是本地 SDXL 的硬约束（其文本编码器 CLIP 只认英文），本项目已不用本地模型。" +
				"中文让这两块审阅界面真正可读。改动后需重跑剧本分镜",
			ShowWhen: map[string][]string{KeyTextBackend: {"deepseek"}}},

		{Key: KeyImageBackend, Group: "图像", Label: "图像后端", Type: "select",
			Options: []string{"seedream", "fake"},
			Help:    "唯一在线后端为火山方舟 Seedream；本地推理不在本版范围"},
		{Key: SecretArkKey, Group: "图像", Label: "火山方舟 API Key", Type: "secret",
			Help:     "方舟控制台签发，仅用于生图；语音合成需另一套网关凭据",
			ShowWhen: map[string][]string{KeyImageBackend: {"seedream"}}},
		{Key: KeySeedreamModel, Group: "图像", Label: "模型", Type: "str",
			ShowWhen: map[string][]string{KeyImageBackend: {"seedream"}}},
		{Key: KeySeedreamBaseURL, Group: "图像", Label: "接入地址", Type: "str",
			ShowWhen: map[string][]string{KeyImageBackend: {"seedream"}}},
		{Key: KeyPanelWidth, Group: "图像", Label: "分镜宽度（px）", Type: "int", Min: 512, Max: 4096,
			Help: "出图尺寸，与成片分辨率无关；合成时按画幅缩放铺满。" +
				"注意 Seedream 5.0 要求宽×高 ≥ 3,686,400 像素，低于此值会被服务端拒绝"},
		{Key: KeyPanelHeight, Group: "图像", Label: "分镜高度（px）", Type: "int", Min: 512, Max: 4096},

		// ── 语音 ──
		{Key: KeyTTSEngine, Group: "语音", Label: "语音引擎", Type: "select",
			Options: []string{"openspeech", "ark_realtime", "fake"},
			Help: "openspeech 走豆包语音的单向流式 HTTP，只需一把 API Key；" +
				"ark_realtime 走方舟边缘网关的 WebSocket，需另行签发网关密钥"},

		{Key: SecretOpenSpeech, Group: "语音", Label: "豆包语音 API Key", Type: "secret",
			Help:     "豆包语音控制台「API Key 管理」签发，与方舟 API Key 无关",
			ShowWhen: map[string][]string{KeyTTSEngine: {"openspeech"}}},
		{Key: KeyOpenSpeechResource, Group: "语音", Label: "模型版本", Type: "select",
			Options: []string{"seed-tts-2.0", "seed-icl-2.0"},
			Help: "seed-tts-2.0 用预置音色；seed-icl-2.0 用声音复刻得到的音色。" +
				"须在语音控制台开通对应服务并为该 API Key 授权，否则返回 45000030",
			ShowWhen: map[string][]string{KeyTTSEngine: {"openspeech"}}},
		{Key: KeyOpenSpeechVoice, Group: "语音", Label: "默认音色", Type: "str",
			Help:     "角色未绑定音色时用它。权威列表见语音控制台的「音色库」",
			ShowWhen: map[string][]string{KeyTTSEngine: {"openspeech"}}},
		{Key: KeyOpenSpeechURL, Group: "语音", Label: "接入地址", Type: "str",
			ShowWhen: map[string][]string{KeyTTSEngine: {"openspeech"}}},

		{Key: SecretArkGateway, Group: "语音", Label: "网关访问密钥", Type: "secret",
			Help: "火山引擎「边缘大模型网关」控制台签发，需在该密钥上绑定 Doubao-语音合成模型。" +
				"方舟 API Key 在此网关无效（返回 30070102）",
			ShowWhen: map[string][]string{KeyTTSEngine: {"ark_realtime"}}},
		{Key: KeyArkTTSModel, Group: "语音", Label: "语音模型", Type: "str",
			ShowWhen: map[string][]string{KeyTTSEngine: {"ark_realtime"}}},
		{Key: KeyArkTTSVoice, Group: "语音", Label: "默认音色", Type: "str",
			Help:     "角色未绑定音色时用它。方舟网关的音色 ID 与豆包语音不通用",
			ShowWhen: map[string][]string{KeyTTSEngine: {"ark_realtime"}}},
		{Key: KeyArkTTSURL, Group: "语音", Label: "网关地址", Type: "str",
			ShowWhen: map[string][]string{KeyTTSEngine: {"ark_realtime"}}},

		{Key: KeyTTSSpeed, Group: "语音", Label: "语速", Type: "str",
			Help:     "1.0 为原速，取值 0.5–2.0",
			ShowWhen: map[string][]string{KeyTTSEngine: {"openspeech", "ark_realtime"}}},

		// ── 合成 ──
		{Key: KeyFfmpegPath, Group: "合成", Label: "FFmpeg 路径", Type: "str",
			Help: "留空则自动探测；GUI 进程不继承 shell PATH，自动探测已覆盖常见安装目录"},
		{Key: KeyBurnSubtitle, Group: "合成", Label: "烧录字幕", Type: "select",
			Options: []string{"true", "false"},
			Help:    "关闭时成片内无字幕，字幕随 subtitle.srt 单独导出"},
		{Key: KeyRenderFPS, Group: "合成", Label: "帧率", Type: "int", Min: 24, Max: 60},
		{Key: KeyVideoWidth, Group: "合成", Label: "成片宽度（px）", Type: "int", Min: 640, Max: 4096},
		{Key: KeyVideoHeight, Group: "合成", Label: "成片高度（px）", Type: "int", Min: 360, Max: 4096},

		// ── 资源 ──
		{Key: KeyImageConcurrency, Group: "资源", Label: "生图并发", Type: "int", Min: 1, Max: 8,
			Help: "兼顾限流与风格稳定，建议不超过 2"},
		{Key: KeyTTSConcurrency, Group: "资源", Label: "语音并发", Type: "int", Min: 1, Max: 8,
			Help: "方舟 Realtime 一条连接同刻只能合成一句，并发即连接数"},
	}
}

func defaults() map[string]string {
	return map[string]string{
		KeyDefaultAspect: model.AspectLandscape, KeyDefaultStyle: model.DefaultStyle,
		KeyDefaultDurationS: "60",

		KeyTextBackend: "deepseek", KeyDeepSeekModel: "deepseek-v4-flash",
		KeyDeepSeekBaseURL: "https://api.deepseek.com", KeyDeepSeekTimeoutS: "600", KeyDeepSeekMaxTokens: "0",
		KeyPromptLang: model.DefaultPromptLang,

		// 默认取 5.0：与 2560×1440 的默认出图尺寸配套（5.0 有 ≥3,686,400 像素的下限）。
		// 模型是否可用取决于账号开通情况，探针会把「模型不存在或无权访问」单独报出来。
		KeyImageBackend: "seedream", KeySeedreamModel: "doubao-seedream-5-0-260128",
		KeySeedreamBaseURL:   "https://ark.cn-beijing.volces.com/api/v3",
		KeySeedreamImagePath: "/images/generations",
		// 2560×1440：既满足 Seedream 5.0 的 ≥3,686,400 像素下限，
		// 又高于 1080p 成片分辨率，缩放到画幅时不会糊
		KeyPanelWidth: "2560", KeyPanelHeight: "1440",

		// 默认走 openspeech：只需一把 API Key，且是普通 HTTP，比边缘网关的
		// WebSocket 事件协议少一整层故障面
		KeyTTSEngine:          "openspeech",
		KeyOpenSpeechURL:      "https://openspeech.bytedance.com/api/v3/tts/unidirectional",
		KeyOpenSpeechResource: "seed-tts-2.0",
		KeyOpenSpeechVoice:    "zh_female_vv_uranus_bigtts",
		KeyArkTTSURL:          "wss://ai-gateway.vei.volces.com/v1/realtime",
		KeyArkTTSModel:        "doubao-tts",
		KeyArkTTSVoice:        "zh_female_kailangjiejie_moon_bigtts",
		KeyTTSSpeed:           "1.0",

		KeyBurnSubtitle: "true", KeyRenderFPS: "30",
		KeyVideoWidth: "1920", KeyVideoHeight: "1080",

		KeyImageConcurrency: "2", KeyTTSConcurrency: "2",
	}
}

// Settings 是配置读写入口。值一律以字符串存储，取用时按需转换——
// 这样新增配置项不必改结构体，前端表单也只处理一种类型。
type Settings struct {
	mu     sync.RWMutex
	path   string
	values map[string]string
	sec    *Secrets
}

func New(paths store.Paths) *Settings {
	return &Settings{path: paths.Settings(), values: map[string]string{}, sec: NewSecrets(paths)}
}

func (s *Settings) Load() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.values = defaults()
	var saved map[string]string
	if err := store.ReadJSON(s.path, &saved); err != nil {
		if !store.IsNotExist(err) {
			return err
		}
		return nil
	}
	for k, v := range saved {
		// 忽略当前 schema 里已不存在的键：旧版本留下的配置项若原样收着，
		// 会在每次保存时被重新写回（它没有默认值可比对），永远清不掉。
		if _, known := s.values[k]; !known {
			continue
		}
		s.values[k] = v
	}
	return nil
}

func (s *Settings) Get(key string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.values[key]
}

func (s *Settings) Int(key string, fallback int) int {
	if n, err := strconv.Atoi(s.Get(key)); err == nil {
		return n
	}
	return fallback
}

func (s *Settings) Bool(key string) bool { return s.Get(key) == "true" }

func (s *Settings) Float(key string, fallback float64) float64 {
	if f, err := strconv.ParseFloat(s.Get(key), 64); err == nil {
		return f
	}
	return fallback
}

// Secret 读取密钥。仅供 Provider 使用，不经由绑定暴露给前端。
func (s *Settings) Secret(key string) string { return s.sec.Get(key) }

// Set 批量写入。密钥自动分流到钥匙串；空值表示"保持原值"，不覆盖。
func (s *Settings) Set(kv map[string]string) error {
	secretKeys := map[string]bool{
		SecretDeepSeekKey: true, SecretArkKey: true,
		SecretArkGateway: true, SecretOpenSpeech: true,
	}
	s.mu.Lock()
	for k, v := range kv {
		if secretKeys[k] {
			continue
		}
		s.values[k] = v
	}
	// 只落盘与默认值不同的项。settings.json 记录的是**用户改过什么**，
	// 而不是某一刻的默认值快照——否则日后调整默认值对既有安装完全无效：
	// 首次保存就把当时的全部默认值冻结进文件，之后 Load 时文件永远压过新默认。
	// 代价是：若用户特意把某项设成与当前默认相同的值，日后默认变了，该项也跟着变。
	def := defaults()
	snapshot := make(map[string]string, len(s.values))
	for k, v := range s.values {
		if dv, ok := def[k]; ok && dv == v {
			continue
		}
		snapshot[k] = v
	}
	s.mu.Unlock()

	for k, v := range kv {
		if !secretKeys[k] || v == "" { // 留空 = 保持原值
			continue
		}
		if err := s.sec.Set(k, v); err != nil {
			return err
		}
	}
	return store.WriteJSON(s.path, snapshot)
}

// ClearSecret 显式删除一个密钥。
func (s *Settings) ClearSecret(key string) error { return s.sec.Delete(key) }

// SecretStorage 返回密钥的实际存储方式，供 UI 标注。
func (s *Settings) SecretStorage() string { return s.sec.Storage() }

// Masked 返回可以安全交给前端的全量配置：普通项原值，密钥项掩码。
// 掩码不是可回写的值——保存时密钥字段留空即表示"保持原值"（见 Set）。
func (s *Settings) Masked() map[string]string {
	s.mu.RLock()
	out := make(map[string]string, len(s.values)+2)
	for k, v := range s.values {
		out[k] = v
	}
	s.mu.RUnlock()

	for _, k := range []string{SecretDeepSeekKey, SecretArkKey, SecretArkGateway, SecretOpenSpeech} {
		out[k] = Mask(s.sec.Get(k))
	}
	return out
}

// Override 只改内存中的这份配置快照，不写 settings.json。
// 供命令行的临时开关使用——改文件再还原的做法一旦中途中断（Ctrl-C、崩溃），
// 就会把用户的真实配置永久留在临时态。
func (s *Settings) Override(kv map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range kv {
		s.values[k] = v
	}
}

// StoryDefaults 是新建故事时的预置参数。
//
// 收成一个结构体是为了只有一处真相：这些默认值曾经散在两个前端表单、服务层
// 与编剧 Provider 四个地方，改一处而漏掉另一处时，界面显示的与实际存下的会不一致。
type StoryDefaults struct {
	AspectRatio string `json:"aspectRatio"`
	Style       string `json:"style"`
	DurationS   int    `json:"durationS"`
}

// StoryDefaults 读取当前配置里的新故事默认值。
func (s *Settings) StoryDefaults() StoryDefaults {
	d := StoryDefaults{
		AspectRatio: s.Get(KeyDefaultAspect),
		Style:       s.Get(KeyDefaultStyle),
		DurationS:   s.Int(KeyDefaultDurationS, 60),
	}
	// 配置被手工改坏时不能把非法值一路带进故事，退回内置默认
	if d.AspectRatio != model.AspectLandscape && d.AspectRatio != model.AspectPortrait {
		d.AspectRatio = model.AspectLandscape
	}
	if d.Style != model.StyleColor && d.Style != model.StyleMono && d.Style != model.StyleFull {
		d.Style = model.DefaultStyle
	}
	if d.DurationS < model.MinDurationS || d.DurationS > model.MaxDurationS {
		d.DurationS = 60
	}
	return d
}
