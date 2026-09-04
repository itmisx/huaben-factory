package model

import "time"

// Project 是一级组织单元 —— 一部剧集。
// 只含元数据与工作目录，不承载流水线状态；持久化于 <work_dir>/project.json。
type Project struct {
	ProjectID   string `json:"project_id"`
	Name        string `json:"name"`        // 剧集名
	Description string `json:"description"` // 一句话简介：题材与受众
	WorkDir     string `json:"work_dir"`    // 绑定后不可更改（PRD FR-8.1c）

	// Stories 是故事摘要缓存（技术方案 §5.2）。
	// 列表页、侧栏树与剧集统计只读这里，任何列表场景都不得读 story.json——
	// story.json 内嵌完整 storyboard，全量加载会打穿冷启动 ≤2s 的预算。
	// 它是缓存不是权威：与 stories/ 实际子目录不符时扫描重建。
	Stories []StorySummary `json:"stories"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// StorySummary 供列表与侧栏使用，字段刻意保持精简。
//
// 命名约定：本类型与 ProjectStats 是**投影**，不受旧项目磁盘格式约束，故用 camelCase
// 与前端保持一致。而 Story / Storyboard / Panel / Line 是**持久化格式**，
// 必须沿用旧项目的 snake_case（PRD 决策 D5），它们原样传给前端时也保持 snake_case。
type StorySummary struct {
	StoryID    string      `json:"storyId"`
	Title      string      `json:"title"`
	Episode    int         `json:"episode"`
	Status     StoryStatus `json:"status"`
	PanelCount int         `json:"panelCount"`
	LineCount  int         `json:"lineCount"`
	HasOutput  bool        `json:"hasOutput"` // output/project.mp4 是否存在
	UpdatedAt  time.Time   `json:"updatedAt"`
}

// SummaryOf 从权威的 Story 生成摘要。hasOutput 由调用方探测文件系统后传入。
func SummaryOf(s *Story, hasOutput bool) StorySummary {
	return StorySummary{
		StoryID:    s.StoryID,
		Title:      s.Title,
		Episode:    s.Episode,
		Status:     s.Status,
		PanelCount: len(storyPanels(s)),
		LineCount:  s.Storyboard.LineCount(),
		HasOutput:  hasOutput,
		UpdatedAt:  s.UpdatedAt,
	}
}

func storyPanels(s *Story) []Panel {
	if s.Storyboard == nil {
		return nil
	}
	return s.Storyboard.Panels
}

// ProjectStats 是列表页与剧集信息头展示的聚合数字。
// 由摘要数组现算，不额外落盘，避免二次不一致（技术方案 §5.2）。
type ProjectStats struct {
	Stories   int `json:"stories"`   // 故事数
	WithVideo int `json:"withVideo"` // 已成片
	Running   int `json:"running"`   // 运行中：有阶段正在执行
	NeedsFix  int `json:"needsFix"`  // 待修复：partial 或 failed
}

// Stats 汇总摘要。「运行中」仅指 compositing；partial 是终态，计入待修复
// （口径见 PRD FR-8.2 与设计稿 03 页脚）。
func (p *Project) Stats() ProjectStats {
	var st ProjectStats
	st.Stories = len(p.Stories)
	for _, s := range p.Stories {
		if s.HasOutput {
			st.WithVideo++
		}
		switch s.Status {
		case StatusCompositing:
			st.Running++
		case StatusPartial, StatusFailed:
			st.NeedsFix++
		}
	}
	return st
}

// NextEpisode 返回下一话的序号。
func (p *Project) NextEpisode() int {
	max := 0
	for _, s := range p.Stories {
		if s.Episode > max {
			max = s.Episode
		}
	}
	return max + 1
}

// Registry 登记 project_id → work_dir，位于 ~/.huaben-factory/registry.json。
// 自定义 work_dir 的项目靠它被发现。
type Registry struct {
	Projects []RegistryEntry `json:"projects"`
}

type RegistryEntry struct {
	ProjectID string `json:"project_id"`
	WorkDir   string `json:"work_dir"`
}
