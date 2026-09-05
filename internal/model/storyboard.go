package model

// 分镜结构。字段的 JSON tag 与旧项目 whiteboard-video 的序列化结果逐字一致，
// 以保证旧的 story.json / storyboard.json 能被本客户端直接读出（PRD 决策 D5）。

// Line 是一句旁白或角色对白，也是 TTS 与字幕的最小单位。
type Line struct {
	Speaker string `json:"speaker"` // "narrator" 或 Character.ID
	Text    string `json:"text"`

	// 运行时填充
	AudioFile string   `json:"audio_file,omitempty"` // 相对故事目录，如 audio/narrator_p01_0.wav
	DurationS *float64 `json:"duration_s,omitempty"` // ffprobe 实测，非估算
	StartS    *float64 `json:"start_s,omitempty"`    // 在整条时间轴上的起点
}

// Panel 是一格分镜。
type Panel struct {
	PanelID        string `json:"panel_id"` // p01, p02 …
	Scene          string `json:"scene"`
	SceneDescCN    string `json:"scene_desc_cn,omitempty"` // 中文画面描述，供人审阅
	VisualPromptEN string `json:"visual_prompt_en"`        // 英文绘图提示词，含风格锚点
	NegativePrompt string `json:"negative_prompt,omitempty"`
	Seed           *int64 `json:"seed,omitempty"`
	Lines          []Line `json:"lines"`

	// 运行时填充
	ImageFile     string   `json:"image_file,omitempty"`    // panels/p01.png
	ImageBackend  string   `json:"image_backend,omitempty"` // 恒为 "seedream"；旧数据可能是 sdxl_local
	ShowStartS    *float64 `json:"show_start_s,omitempty"`
	ShowDurationS *float64 `json:"show_duration_s,omitempty"`
}

// Character 由编剧依命题生成，不是用户输入（PRD FR-2.5b）。
// AppearanceEN 会在每格提示词中逐字复用以保证形象一致性，
// 因此修改它等同于改动全部相关分镜（FR-2.5c）。
type Character struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	AppearanceCN string `json:"appearance_cn"`
	AppearanceEN string `json:"appearance_en"`
	// 择音线索：由编剧随角色一并给出，用于从预置音色目录里自动选一把。
	// 存的是「线索」而非音色——目录会换、匹配规则会调，但角色的性别年龄气质不变。
	Gender  string `json:"gender,omitempty"`  // 男 | 女
	Age     string `json:"age,omitempty"`     // 儿童 | 少年 | 青年 | 中年 | 老年
	Persona string `json:"persona,omitempty"` // 气质关键词，如「活泼 好奇」

	VoiceID  string `json:"voice_id,omitempty"`  // 在线音色标识，第③步绑定
	VoiceRef string `json:"voice_ref,omitempty"` // 旧数据的本地参考音频；仅 local_http 通道使用
	ImageRef string `json:"image_ref,omitempty"` // input/<id>.png 定妆图
}

const (
	AspectLandscape = "16:9"
	AspectPortrait  = "9:16"

	StyleMono  = "whiteboard_bw"
	StyleColor = "whiteboard_color"

	// DefaultStyle 是新故事的默认画风。默认值曾散在编剧、服务层与两个表单里，
	// 四处各写一份必然漂移——集中在这里，改一处即全链路生效。
	DefaultStyle = StyleColor

	// 提示词语言。字段名保留 _en 后缀是历史包袱（持久化格式沿用旧项目，
	// 见决策 D5），其内容按此项决定语言，不再必然是英文。
	PromptLangZH = "zh"
	PromptLangEN = "en"

	// 默认中文：Seedream 是国产模型，官方文档明确「所有模型均支持中英文提示词」，
	// 且中文提示词让「形象锚点」「绘图提示词」这两块审阅界面真正可读——
	// 形象锚点是跨格一致性的唯一依据，最该被看懂的恰恰是它。
	DefaultPromptLang = PromptLangZH

	SpeakerNarrator = "narrator"
)

// Storyboard 是编剧（M2）的产出，M2–M6 各阶段共享。
type Storyboard struct {
	Version         int         `json:"version"` // 恒为 1
	Title           string      `json:"title"`
	DurationTargetS int         `json:"duration_target_s"`
	AspectRatio     string      `json:"aspect_ratio"` // 16:9 | 9:16
	Style           string      `json:"style"`        // whiteboard_bw | whiteboard_color
	Characters      []Character `json:"characters"`
	Panels          []Panel     `json:"panels"`
}

// LineCount 返回全部分镜的台词总句数。
func (s *Storyboard) LineCount() int {
	if s == nil {
		return 0
	}
	n := 0
	for i := range s.Panels {
		n += len(s.Panels[i].Lines)
	}
	return n
}

// Panel 按 panel_id 查找，返回指针以便就地修改。
func (s *Storyboard) Panel(panelID string) *Panel {
	if s == nil {
		return nil
	}
	for i := range s.Panels {
		if s.Panels[i].PanelID == panelID {
			return &s.Panels[i]
		}
	}
	return nil
}

// Character 按 id 查找。speaker 为 "narrator" 时返回 nil。
func (s *Storyboard) Character(id string) *Character {
	if s == nil || id == SpeakerNarrator {
		return nil
	}
	for i := range s.Characters {
		if s.Characters[i].ID == id {
			return &s.Characters[i]
		}
	}
	return nil
}
