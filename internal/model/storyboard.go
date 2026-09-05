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
// Appearance 会被逐字注入每格提示词以保证跨格形象一致，
// 因此修改它等同于改动全部相关分镜（FR-2.5c）。
type Character struct {
	ID   string `json:"id"`
	Name string `json:"name"`

	// Appearance 是角色的固定长相描述，语言随提示词语言（prompt_lang）。
	//
	// 旧数据分 appearance_cn / appearance_en 两个字段：那是本地 SDXL 时代的分工，
	// 其文本编码器 CLIP 只认英文，于是中文给人看、英文喂模型。换成 Seedream
	// （支持中文）并把提示词默认改为中文后，两个字段装的是同一份内容，
	// 模型却还要写两遍。合并为一个字段，读取旧数据时由 legacy 字段回填。
	Appearance string `json:"appearance"`

	// 以下两个仅为读取旧故事保留，不再写入新数据。
	LegacyAppearanceCN string `json:"appearance_cn,omitempty"`
	LegacyAppearanceEN string `json:"appearance_en,omitempty"`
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

	// 前两档是白板画风：纯白底 + 黑墨线，区别只在上不上淡彩。
	// StyleFull 是另一个画种，不共享白板骨架——白板整幅接近纯白，
	// 发到手机端短视频平台时，右侧那排白色的点赞/评论图标会与画面糊在一起。
	StyleMono  = "whiteboard_bw"
	StyleColor = "whiteboard_color"
	StyleFull  = "full_color"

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

	// 目标时长的可用范围（秒）。
	//
	// 上限不是产品口味问题，是硬约束：格数 = ceil(时长/6)，而全部格子要在
	// **一次** API 调用里产出。时长越长，单次要生成的 JSON 越长，耗时线性增长；
	// 超过单次超时后会被判为可重试，于是反复重试到预算耗尽，每次白烧几百秒，
	// 最后报一个「超时」——用户完全看不出真实原因是「这个时长根本做不出来」。
	// 与其让他选一个必然失败的值，不如直接不给选。
	//
	// 真要支持更长的片子，正确做法是「先出大纲再分批生成」，不是调大这个数。
	MinDurationS = 15
	MaxDurationS = 180

	SpeakerNarrator = "narrator"
)

// Storyboard 是编剧（M2）的产出，M2–M6 各阶段共享。
type Storyboard struct {
	Version         int         `json:"version"` // 恒为 1
	Title           string      `json:"title"`
	DurationTargetS int         `json:"duration_target_s"`
	AspectRatio     string      `json:"aspect_ratio"` // 16:9 | 9:16
	Style           string      `json:"style"`        // whiteboard_bw | whiteboard_color | full_color
	Characters      []Character `json:"characters"`
	Panels          []Panel     `json:"panels"`
}

// LineCount 返回全部分镜的台词总句数。
// Normalize 把旧数据补齐到当前字段形态。读取后调用一次即可。
//
// 磁盘格式与旧项目兼容是决策 D5 的要求，所以不做一次性迁移脚本：
// 旧故事原样躺在磁盘上，读进来时回填，下次保存自然写成新字段。
func (s *Storyboard) Normalize() {
	if s == nil {
		return
	}
	for i := range s.Characters {
		c := &s.Characters[i]
		if c.Appearance != "" {
			continue
		}
		// 优先取 _cn：中文档下两者内容相同，而英文档下 _cn 才是给人读的那份
		if c.LegacyAppearanceCN != "" {
			c.Appearance = c.LegacyAppearanceCN
		} else {
			c.Appearance = c.LegacyAppearanceEN
		}
	}
}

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
