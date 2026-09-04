package services

import (
	"context"

	"github.com/wailsapp/wails/v3/pkg/application"
	"strings"

	"github.com/google/uuid"

	"huaben-factory/internal/model"
	"huaben-factory/internal/store"
)

// ProjectService 管理一级单元 —— 剧集。
type ProjectService struct {
	deps *Deps
}

func NewProjectService(d *Deps) *ProjectService { return &ProjectService{deps: d} }

// ServiceStartup 加载 registry 与各项目的 project.json，并对摘要做一次自愈。
// 这里不做任何网络请求：返回 error 会阻止应用启动。
func (s *ProjectService) ServiceStartup(context.Context, application.ServiceOptions) error {
	if err := s.deps.Store.Load(); err != nil {
		return err
	}
	for _, p := range s.deps.Store.ListProjects() {
		if s.deps.Store.SummariesStale(p.ProjectID) {
			_, _ = s.deps.Store.RebuildSummaries(p.ProjectID)
		}
	}
	return nil
}

// ProjectView 是列表页与侧栏所需的投影。统计数字由摘要现算，不读 story.json。
type ProjectView struct {
	ProjectID   string               `json:"projectId"`
	Name        string               `json:"name"`
	Description string               `json:"description"`
	WorkDir     string               `json:"workDir"`
	Stats       model.ProjectStats   `json:"stats"`
	Stories     []model.StorySummary `json:"stories"`
	UpdatedAt   string               `json:"updatedAt"`
}

func viewOf(p *model.Project) ProjectView {
	return ProjectView{
		ProjectID: p.ProjectID, Name: p.Name, Description: p.Description,
		WorkDir: p.WorkDir, Stats: p.Stats(), Stories: p.Stories,
		UpdatedAt: p.UpdatedAt.Format("2006-01-02 15:04"),
	}
}

func (s *ProjectService) List() []ProjectView {
	ps := s.deps.Store.ListProjects()
	out := make([]ProjectView, 0, len(ps))
	for _, p := range ps {
		out = append(out, viewOf(p))
	}
	return out
}

func (s *ProjectService) Get(projectID string) (*ProjectView, error) {
	p, err := s.deps.Store.Project(projectID)
	if err != nil {
		return nil, err
	}
	v := viewOf(p)
	return &v, nil
}

type CreateProjectIn struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	WorkDir     string `json:"workDir"` // 留空则落在 ~/.huaben-factory/projects/<id>/
}

func (s *ProjectService) Create(in CreateProjectIn) (*ProjectView, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, model.Errf(model.CodeInvalidInput, "项目名称不能为空")
	}
	p, err := s.deps.Store.CreateProject(uuid.NewString(), name,
		strings.TrimSpace(in.Description), strings.TrimSpace(in.WorkDir))
	if err != nil {
		return nil, err
	}
	v := viewOf(p)
	return &v, nil
}

// Update 仅接受名称与简介。工作目录一经绑定即锁定（PRD FR-8.1c），
// 因此入参里刻意没有 workDir 字段。
type UpdateProjectIn struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (s *ProjectService) Update(projectID string, in UpdateProjectIn) (*ProjectView, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, model.Errf(model.CodeInvalidInput, "项目名称不能为空")
	}
	p, err := s.deps.Store.UpdateProject(projectID, name, strings.TrimSpace(in.Description))
	if err != nil {
		return nil, err
	}
	v := viewOf(p)
	return &v, nil
}

// Delete 要求 confirmName 与项目名完全匹配。
// 这不是装饰：删除会连带该剧集下全部故事的分镜、音频与成片，且不提供撤销。
func (s *ProjectService) Delete(projectID, confirmName string) error {
	p, err := s.deps.Store.Project(projectID)
	if err != nil {
		return err
	}
	if confirmName != p.Name {
		return model.Errf(model.CodeInvalidInput, "请输入项目名称以确认删除")
	}
	return s.deps.Store.DeleteProject(projectID)
}

// DefaultWorkDir 供新建对话框预填。UI 会把它显示为「默认」值而非留空占位。
func (s *ProjectService) DefaultWorkDir() string {
	return store.NewPathsAt(s.deps.Store.Paths().Root).DefaultProjects()
}
