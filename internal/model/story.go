package model

import "time"

// 阶段名。与技术方案 §5.3 的状态机一致，也是 story.json 中 stages 的 key。
const (
	StageStoryboard = "storyboard"
	StageImage      = "image"
	StageAudio      = "audio"
	StageTiming     = "timing"
	StageCompose    = "compose"
)

// StageOrder 是阶段的呈现顺序（对应工作台 ①—⑤）。
var StageOrder = []string{StageStoryboard, StageImage, StageAudio, StageTiming, StageCompose}

// StageDeps 是阶段的前置依赖。可达性由此推导，前端不得自行判断（技术方案 §5.3b）。
//
//	storyboard ─┬─▶ image ─┐
//	            └─▶ audio ─┴─▶ timing ─▶ compose
var StageDeps = map[string][]string{
	StageStoryboard: nil,
	StageImage:      {StageStoryboard},
	StageAudio:      {StageStoryboard},
	StageTiming:     {StageImage, StageAudio},
	StageCompose:    {StageTiming},
}

type StageState string

const (
	StagePending StageState = "pending"
	StageRunning StageState = "running"
	StageDone    StageState = "done"
	StageFailed  StageState = "failed"
	StageSkipped StageState = "skipped" // 缓存命中跳过
)

// Settled 表示该阶段已产出可用结果（done 或缓存命中的 skipped）。
func (s StageState) Settled() bool { return s == StageDone || s == StageSkipped }

type StoryStatus string

const (
	StatusDraft           StoryStatus = "draft"
	StatusStoryboardReady StoryStatus = "storyboard_ready"
	StatusImagesDone      StoryStatus = "images_done"
	StatusAudioDone       StoryStatus = "audio_done"
	StatusTimingReady     StoryStatus = "timing_ready"
	StatusCompositing     StoryStatus = "compositing"
	StatusDone            StoryStatus = "done"
	StatusPartial         StoryStatus = "partial" // 终态：有单项失败，需人工修复
	StatusFailed          StoryStatus = "failed"
)

// Story 是二级工作单元 —— 剧集中的一话，产出一条视频。
// 持久化于 <work_dir>/stories/<story_id>/story.json（原子写）。
type Story struct {
	ProjectID string `json:"project_id"`
	StoryID   string `json:"story_id"`
	Title     string `json:"title"`
	Episode   int    `json:"episode,omitempty"` // 剧集内序位；缺省按创建顺序
	Topic     string `json:"topic,omitempty"`
	Script    string `json:"script,omitempty"`

	Status     StoryStatus           `json:"status"`
	Stages     map[string]StageState `json:"stages"`
	Storyboard *Storyboard           `json:"storyboard,omitempty"`
	Error      string                `json:"error,omitempty"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// NewStages 返回全部 pending 的阶段表。
func NewStages() map[string]StageState {
	m := make(map[string]StageState, len(StageOrder))
	for _, s := range StageOrder {
		m[s] = StagePending
	}
	return m
}

// Stage 读取阶段状态；未登记视为 pending。
func (s *Story) Stage(name string) StageState {
	if s.Stages == nil {
		return StagePending
	}
	if v, ok := s.Stages[name]; ok {
		return v
	}
	return StagePending
}

// StageReady 表示该阶段的全部前置均已产出，可以运行。
func (s *Story) StageReady(name string) bool {
	for _, dep := range StageDeps[name] {
		if !s.Stage(dep).Settled() {
			return false
		}
	}
	return true
}

// MaxReadyStage 返回可达的最高阶段序号（1-based，对应工作台步骤号）。
// 超出该序号的步骤在 UI 上禁用（PRD FR-8.3c）。
func (s *Story) MaxReadyStage() int {
	max := 0
	for i, name := range StageOrder {
		if s.StageReady(name) {
			max = i + 1
		}
	}
	return max
}

// FirstIncomplete 返回首个未产出的阶段名；全部完成时返回空串。
// 「运行到本步 / 运行到成片」以此为起点（技术方案 §5.3b）。
func (s *Story) FirstIncomplete() string {
	for _, name := range StageOrder {
		if !s.Stage(name).Settled() {
			return name
		}
	}
	return ""
}

// Running 表示有阶段正在执行。此时故事板与基本信息须置为只读（PRD FR-8.5f）。
func (s *Story) Running() bool {
	for _, name := range StageOrder {
		if s.Stage(name) == StageRunning {
			return true
		}
	}
	return false
}

// Dependents 返回直接或间接依赖 stage 的全部阶段，按 StageOrder 排列，不含自身。
//
// 必须按 StageDeps 推导，不能简单地取 StageOrder 里它之后的那些：
// image 与 audio 是并列的兄弟，都只依赖 storyboard——重跑 image 不该把 audio 作废。
func Dependents(stage string) []string {
	dependsOn := map[string]bool{stage: true}
	// StageOrder 已是拓扑序，一遍即可传播
	for _, name := range StageOrder {
		for _, dep := range StageDeps[name] {
			if dependsOn[dep] {
				dependsOn[name] = true
				break
			}
		}
	}
	var out []string
	for _, name := range StageOrder {
		if name != stage && dependsOn[name] {
			out = append(out, name)
		}
	}
	return out
}

// InvalidateDependents 把依赖 stage 的下游中已产出的那些重置为 pending。
//
// 重跑某一步之后，它的下游产物就过期了：重跑「分镜画面」而不作废「成片导出」，
// 界面会显示成片已完成，可那个视频用的还是旧图。
func (s *Story) InvalidateDependents(stage string) []string {
	if s.Stages == nil {
		s.Stages = NewStages()
	}
	var changed []string
	for _, name := range Dependents(stage) {
		if s.Stages[name].Settled() {
			s.Stages[name] = StagePending
			changed = append(changed, name)
		}
	}
	return changed
}

// InvalidateFrom 把指定阶段及其全部下游重置为 pending，用于「改动使下游失效」。
func (s *Story) InvalidateFrom(stage string) []string {
	if s.Stages == nil {
		s.Stages = NewStages()
	}
	idx := -1
	for i, name := range StageOrder {
		if name == stage {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil
	}
	var changed []string
	for _, name := range StageOrder[idx:] {
		if s.Stages[name] != StagePending {
			s.Stages[name] = StagePending
			changed = append(changed, name)
		}
	}
	return changed
}
