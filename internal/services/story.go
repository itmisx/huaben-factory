package services

import (
	"context"

	"github.com/wailsapp/wails/v3/pkg/application"
	"strings"

	"github.com/google/uuid"

	"huaben-factory/internal/model"
	"huaben-factory/internal/orchestr"
	tts "huaben-factory/internal/provider/tts"
	"huaben-factory/internal/store"
)

// StoryService 管理二级单元 —— 剧集中的一话。
type StoryService struct {
	deps *Deps
}

func NewStoryService(d *Deps) *StoryService { return &StoryService{deps: d} }

// ServiceStartup 清理强杀残留的 running 阶段。
// 进程死掉时锁已释放但状态还停在 running，不清理的话该故事永远显示"运行中"。
func (s *StoryService) ServiceStartup(context.Context, application.ServiceOptions) error {
	for _, p := range s.deps.Store.ListProjects() {
		for _, sum := range p.Stories {
			_ = s.deps.Store.ResetRunningStages(p.ProjectID, sum.StoryID)
		}
	}
	return nil
}

// StoryView 是工作台所需的全量快照。进入工作台时拉一次，其后靠事件增量更新。
type StoryView struct {
	ProjectID  string                      `json:"projectId"`
	StoryID    string                      `json:"storyId"`
	Title      string                      `json:"title"`
	Episode    int                         `json:"episode"`
	Topic      string                      `json:"topic"`
	Script     string                      `json:"script"`
	Status     model.StoryStatus           `json:"status"`
	Stages     map[string]model.StageState `json:"stages"`
	Storyboard *model.Storyboard           `json:"storyboard,omitempty"`
	Error      string                      `json:"error,omitempty"`

	// 派生字段：由后端算好交给前端，避免前后端两套判定逻辑
	MaxReadyStage   int    `json:"maxReadyStage"`   // 超出此序号的步骤在 UI 上禁用
	FirstIncomplete string `json:"firstIncomplete"` // 「运行到本步」的起点
	Running         bool   `json:"running"`         // 为真时故事板与基本信息置只读
}

func storyView(st *model.Story) StoryView {
	return StoryView{
		ProjectID: st.ProjectID, StoryID: st.StoryID, Title: st.Title, Episode: st.Episode,
		Topic: st.Topic, Script: st.Script, Status: st.Status, Stages: st.Stages,
		Storyboard: st.Storyboard, Error: st.Error,
		MaxReadyStage: st.MaxReadyStage(), FirstIncomplete: st.FirstIncomplete(), Running: st.Running(),
	}
}

func (s *StoryService) Get(projectID, storyID string) (*StoryView, error) {
	st, err := s.deps.Store.LoadStory(projectID, storyID)
	if err != nil {
		return nil, err
	}
	v := storyView(st)
	return &v, nil
}

// CreateStoryIn 不含角色：角色表是编剧的产出而非用户输入（PRD FR-2.5b）。
type CreateStoryIn struct {
	Title       string `json:"title"`
	Topic       string `json:"topic"`       // 一句话命题
	Script      string `json:"script"`      // 或粘贴的现成脚本
	DurationS   int    `json:"durationS"`   // 目标时长
	AspectRatio string `json:"aspectRatio"` // 16:9 | 9:16
	Style       string `json:"style"`       // whiteboard_bw | whiteboard_color | full_color
}

func (in CreateStoryIn) validate() error {
	if strings.TrimSpace(in.Title) == "" {
		return model.Errf(model.CodeInvalidInput, "故事标题不能为空")
	}
	if strings.TrimSpace(in.Topic) == "" && strings.TrimSpace(in.Script) == "" {
		return model.Errf(model.CodeInvalidInput, "请填写一句话命题或粘贴脚本")
	}
	if in.AspectRatio != "" && in.AspectRatio != model.AspectLandscape && in.AspectRatio != model.AspectPortrait {
		return model.Errf(model.CodeInvalidInput, "画幅取值非法：%s", in.AspectRatio)
	}
	return validDuration(in.DurationS)
}

// validDuration 校验目标时长。0 表示沿用默认值，不算错。
//
// 此前只有前端 input 的 min/max 属性，后端一行不查——绕过界面即失效，
// 而一个过大的时长不会在提交时报错，会在编剧那一步反复超时后才失败。
func validDuration(d int) error {
	if d == 0 || (d >= model.MinDurationS && d <= model.MaxDurationS) {
		return nil
	}
	return model.Errf(model.CodeInvalidInput,
		"目标时长需在 %d–%d 秒之间，实得 %d 秒。更长的片子需要分批生成，暂不支持",
		model.MinDurationS, model.MaxDurationS, d)
}

func (s *StoryService) Create(projectID string, in CreateStoryIn) (*StoryView, error) {
	if err := in.validate(); err != nil {
		return nil, err
	}
	st, err := s.deps.Store.CreateStory(projectID, uuid.NewString(),
		strings.TrimSpace(in.Title), strings.TrimSpace(in.Topic), strings.TrimSpace(in.Script))
	if err != nil {
		return nil, err
	}
	// 未指定的参数取配置里的「基础」默认值，而不是写死的常量——
	// 一个剧集的画幅画风通常整季一致，不该每新建一话都重选。
	def := s.deps.Cfg.StoryDefaults()
	// 参数暂存于一个空 storyboard 骨架，编剧阶段会填充其余部分
	st.Storyboard = &model.Storyboard{
		Version: 1, Title: st.Title,
		DurationTargetS: orDefault(in.DurationS, def.DurationS),
		AspectRatio:     orDefaultStr(in.AspectRatio, def.AspectRatio),
		Style:           orDefaultStr(in.Style, def.Style),
	}
	if err := s.deps.Store.SaveStory(st); err != nil {
		return nil, err
	}
	s.deps.Bus.Status(projectID, st.StoryID, st.Status, "", 0, 0)
	v := storyView(st)
	return &v, nil
}

// UpdateStoryIn 是基本信息表单的入参，与新建共用同一组字段。
type UpdateStoryIn = CreateStoryIn

// Update 保存基本信息，并返回**被置为失效的阶段列表**供前端就地提示。
// 不同字段的波及范围不同，这里是唯一的判定处——前端不得自行推断（PRD FR-8.2c）。
func (s *StoryService) Update(projectID, storyID string, in UpdateStoryIn) (*StoryView, []string, error) {
	if err := in.validate(); err != nil {
		return nil, nil, err
	}
	st, err := s.deps.Store.LoadStory(projectID, storyID)
	if err != nil {
		return nil, nil, err
	}
	if st.Running() {
		return nil, nil, model.Errf(model.CodeConflict, "运行中不可编辑，请先终止")
	}

	invalidateFrom := ""
	note := func(stage string) {
		// 取更靠前的那个阶段：多字段同时改动时以影响最大的为准
		if invalidateFrom == "" || stageIndex(stage) < stageIndex(invalidateFrom) {
			invalidateFrom = stage
		}
	}
	if strings.TrimSpace(in.Topic) != st.Topic || strings.TrimSpace(in.Script) != st.Script {
		note(model.StageStoryboard) // 内容来源变了，整条重来
	}
	if sb := st.Storyboard; sb != nil {
		if in.DurationS != 0 && in.DurationS != sb.DurationTargetS {
			note(model.StageStoryboard) // 时长反推字数与格数，同样要重编
		}
		if in.AspectRatio != "" && in.AspectRatio != sb.AspectRatio {
			// 画幅只影响出图时的宽高，那是运行时才读的，剧本不必重编
			note(model.StageImage)
		}
		if in.Style != "" && in.Style != sb.Style {
			// 画风必须从剧本分镜重来，不能只重出图。
			//
			// 风格锚点是生成故事板时就烤进 visual_prompt_en 的（ComposePrompt
			// 只在 GenerateStoryboard 里调用），而出图直接用存下来的那一串。
			// 只作废出图的话，重跑用的还是旧锚点——改了画风却什么也没发生，
			// 界面还报告「已重跑」，是最难查的那种「成功了但没生效」。
			//
			// 而且编剧提示词本身就带画风（见 deepseek.go 的「画风：…」），
			// 画面描述是照着当时的画风写的，光换锚点也不对。
			note(model.StageStoryboard)
		}
	}

	st.Title = strings.TrimSpace(in.Title)
	st.Topic = strings.TrimSpace(in.Topic)
	st.Script = strings.TrimSpace(in.Script)
	if st.Storyboard != nil {
		if in.DurationS != 0 {
			// 范围已由函数开头的 in.validate() 统一把关（UpdateStoryIn 是
			// CreateStoryIn 的别名，共用同一套校验）
			st.Storyboard.DurationTargetS = in.DurationS
		}
		if in.AspectRatio != "" {
			st.Storyboard.AspectRatio = in.AspectRatio
		}
		if in.Style != "" {
			st.Storyboard.Style = in.Style
		}
		st.Storyboard.Title = st.Title
	}

	var invalidated []string
	if invalidateFrom != "" {
		invalidated = st.InvalidateFrom(invalidateFrom)
		st.Status = statusFromStages(st)
	}
	if err := s.deps.Store.SaveStory(st); err != nil {
		return nil, nil, err
	}
	s.deps.Bus.Status(projectID, storyID, st.Status, "", 0, 0)
	v := storyView(st)
	return &v, invalidated, nil
}

// Clone 复制故事板与参数，但**不复制产物**——新故事回到 draft 从头跑。
// 这也是跨剧集"转移"的替代方案：故事目录物理隶属所属项目，不支持真正的移动。
func (s *StoryService) Clone(projectID, storyID string) (*StoryView, error) {
	src, err := s.deps.Store.LoadStory(projectID, storyID)
	if err != nil {
		return nil, err
	}
	dst, err := s.deps.Store.CreateStory(projectID, uuid.NewString(),
		src.Title+"（副本）", src.Topic, src.Script)
	if err != nil {
		return nil, err
	}
	if src.Storyboard != nil {
		sb := *src.Storyboard
		sb.Panels = nil // 产物相关字段一并丢弃，避免指向源故事的文件
		for _, p := range src.Storyboard.Panels {
			p.ImageFile, p.ShowStartS, p.ShowDurationS = "", nil, nil
			lines := make([]model.Line, len(p.Lines))
			for i, l := range p.Lines {
				l.AudioFile, l.DurationS, l.StartS = "", nil, nil
				lines[i] = l
			}
			p.Lines = lines
			sb.Panels = append(sb.Panels, p)
		}
		sb.Title = dst.Title
		dst.Storyboard = &sb
		dst.Stages[model.StageStoryboard] = model.StageDone
		dst.Status = model.StatusStoryboardReady
	}
	if err := s.deps.Store.SaveStory(dst); err != nil {
		return nil, err
	}
	s.deps.Bus.Status(projectID, dst.StoryID, dst.Status, "", 0, 0)
	v := storyView(dst)
	return &v, nil
}

// Run 触发运行。异步返回，进度经事件推送。
//
// 作用域由 stages 决定，与顶栏两个按钮对应：
//   - 「运行到本步」→ stages 为 [首个未完成 … 当前步]
//   - 「运行到成片」→ stages 为空或 ["all"]
func (s *StoryService) Run(projectID, storyID string, req orchestr.RunRequest) error {
	if _, err := s.deps.Store.LoadStory(projectID, storyID); err != nil {
		return err
	}
	return s.deps.Runner.Run(projectID, storyID, req)
}

// Cancel 终止运行。context 会传播到所有在途请求与子进程。
func (s *StoryService) Cancel(projectID, storyID string) error {
	return s.deps.Runner.Cancel(storyID)
}

// RegeneratePanel 单格重绘。PromptOverride 为空表示沿用故事板中的提示词；
// Persist 为假即「仅本次生效」，不写回故事板。
func (s *StoryService) RegeneratePanel(projectID, storyID, panelID string, opt RegenOpt) error {
	st, err := s.deps.Store.LoadStory(projectID, storyID)
	if err != nil {
		return err
	}
	if opt.PromptOverride != "" {
		pn := st.Storyboard.Panel(panelID)
		if pn == nil {
			return model.Errf(model.CodeNotFound, "分镜不存在：%s", panelID)
		}
		if opt.Persist {
			pn.VisualPromptEN = opt.PromptOverride
			if err := s.deps.Store.SaveStory(st); err != nil {
				return err
			}
		}
	}
	return s.deps.Runner.Run(projectID, storyID, orchestr.RunRequest{
		Stages: []string{model.StageImage}, Panels: []string{panelID}, Force: true,
	})
}

// RegenOpt 是重绘弹层的入参。
//
// 曾经还有一个 Seed 字段，但 RegeneratePanel 从未读过它——前端认真填了个数字，
// 到这里就被丢掉。界面上是个从未起作用的输入框，已删。
type RegenOpt struct {
	PromptOverride string `json:"promptOverride"`
	Persist        bool   `json:"persist"` // 写回故事板，还是仅本次生效
}

// ResynthLine 单句重录。
func (s *StoryService) ResynthLine(projectID, storyID, panelID string, lineIdx int) error {
	return s.deps.Runner.Run(projectID, storyID, orchestr.RunRequest{
		Stages: []string{model.StageAudio},
		Lines:  []string{orchestr.LineKey(panelID, lineIdx)},
		Force:  true,
	})
}

func (s *StoryService) Delete(projectID, storyID string) error {
	return s.deps.Store.DeleteStory(projectID, storyID)
}

// ── 辅助 ──

func stageIndex(stage string) int {
	for i, n := range model.StageOrder {
		if n == stage {
			return i
		}
	}
	return len(model.StageOrder)
}

// statusFromStages 依阶段状态推导故事状态，保证两者不脱节。
func statusFromStages(st *model.Story) model.StoryStatus {
	switch {
	case !st.Stage(model.StageStoryboard).Settled():
		return model.StatusDraft
	case !st.Stage(model.StageImage).Settled() || !st.Stage(model.StageAudio).Settled():
		return model.StatusStoryboardReady
	case !st.Stage(model.StageTiming).Settled():
		return model.StatusAudioDone
	case !st.Stage(model.StageCompose).Settled():
		return model.StatusTimingReady
	default:
		return model.StatusDone
	}
}

func orDefault(v, d int) int {
	if v == 0 {
		return d
	}
	return v
}

func orDefaultStr(v, d string) string {
	if v == "" {
		return d
	}
	return v
}

// RevealArtifact 在系统文件管理器中定位该故事目录下的某个产物。
//
// 路径在 Go 侧拼接并做包含性校验：前端只持有相对路径，把故事的绝对目录
// 下放给前端既无必要，也让 ../ 穿越有了可乘之机。
func (s *StoryService) RevealArtifact(projectID, storyID, rel string) error {
	p, err := s.deps.Store.Project(projectID)
	if err != nil {
		return err
	}
	full, ok := safeJoin(store.StoryDir(p.WorkDir, storyID), rel)
	if !ok {
		return model.Errf(model.CodeInvalidInput, "非法的产物路径：%s", rel)
	}
	return NewSystemServiceLazy(s.deps).RevealInFolder(full)
}

// Voices 返回可选音色目录，供角色页做下拉手动改。
// 自动选出的那把不一定次次贴切，得让人一眼看到候选并换掉。
func (s *StoryService) Voices() []tts.VoiceInfo { return tts.Catalog() }

// SetCharacterVoice 手动指定某角色的音色；传空串表示退回默认音色。
//
// 音色不是编剧的产出而是用户的选择，因此单独一个入口写回，
// 不走 UpdateStoryIn——那份入参一改就会作废后续阶段，而换音色只影响配音。
func (s *StoryService) SetCharacterVoice(projectID, storyID, charID, voiceID string) error {
	st, err := s.deps.Store.LoadStory(projectID, storyID)
	if err != nil {
		return err
	}
	if st.Storyboard == nil {
		return model.Errf(model.CodeNotFound, "尚无故事板")
	}
	// 运行中拒绝改动，与 Update 一致。这里是「读—改—写」：Load 出一份副本改完再存，
	// 而 runner 全程持有自己那份 st，收尾时一存就把音色改动整个覆盖掉。
	// 何况运行中改音色对已合成的台词本来也不生效，明说不行比静默丢失诚实。
	if st.Running() {
		return model.Errf(model.CodeConflict, "运行中不可改音色，请先终止")
	}
	for i := range st.Storyboard.Characters {
		if st.Storyboard.Characters[i].ID == charID {
			st.Storyboard.Characters[i].VoiceID = voiceID
			return s.deps.Store.SaveStory(st)
		}
	}
	return model.Errf(model.CodeNotFound, "角色不存在：%s", charID)
}
