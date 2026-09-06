package store

import (
	"os"
	"sort"
	"sync"
	"time"

	"huaben-factory/internal/model"
)

// Store 是磁盘仓库。所有 JSON 落盘走原子写；
// 每个故事一把锁，保证"读—改—写"不丢更新。
type Store struct {
	paths Paths

	mu       sync.RWMutex // 保护 registry 与 projects 缓存
	registry model.Registry
	projects map[string]*model.Project // project_id → 已加载的项目（含摘要）

	storyMu sync.Mutex
	locks   map[string]*sync.RWMutex // work_dir+story_id → 锁
}

func New(p Paths) *Store {
	return &Store{
		paths:    p,
		projects: map[string]*model.Project{},
		locks:    map[string]*sync.RWMutex{},
	}
}

func (s *Store) Paths() Paths { return s.paths }

// Load 在应用启动时调用：建根目录 → 读 registry → 逐个加载 project.json。
// 只读 N 个小文件，不碰任何 story.json——列表与侧栏所需的数字全部来自项目内的摘要缓存。
func (s *Store) Load() error {
	if err := s.paths.EnsureRoot(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := ReadJSON(s.paths.Registry(), &s.registry); err != nil && !IsNotExist(err) {
		return model.Wrap(err, model.CodeInternal, "registry.json 解析失败")
	}

	s.projects = map[string]*model.Project{}
	var alive []model.RegistryEntry
	for _, e := range s.registry.Projects {
		wd := s.workDirOf(e)
		var p model.Project
		if err := ReadJSON(ProjectFile(wd), &p); err != nil {
			// 目录被用户移走或删除：跳过登记，不阻断启动。
			continue
		}
		p.WorkDir = wd
		s.projects[p.ProjectID] = &p
		alive = append(alive, e)
	}
	if len(alive) != len(s.registry.Projects) {
		s.registry.Projects = alive
		_ = WriteJSON(s.paths.Registry(), &s.registry)
	}
	return nil
}

// workDirOf 解析登记项的工作目录；空值表示落在默认工作区。
func (s *Store) workDirOf(e model.RegistryEntry) string {
	if e.WorkDir != "" {
		return e.WorkDir
	}
	return s.paths.DefaultWorkDir(e.ProjectID)
}

// ── 项目 ──

func (s *Store) ListProjects() []*model.Project {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*model.Project, 0, len(s.projects))
	for _, p := range s.projects {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out
}

func (s *Store) Project(id string) (*model.Project, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.projects[id]
	if !ok {
		return nil, model.Errf(model.CodeNotFound, "项目不存在：%s", id)
	}
	return p, nil
}

// CreateProject 建目录 → 写 project.json → 登记 registry。
// workDir 为空则落在默认工作区。
func (s *Store) CreateProject(id, name, description, workDir string) (*model.Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry := model.RegistryEntry{ProjectID: id, WorkDir: workDir}
	wd := s.workDirOf(entry)
	if err := os.MkdirAll(StoriesDir(wd), 0o755); err != nil {
		return nil, model.Wrap(err, model.CodeInternal, "无法创建工作目录")
	}
	now := time.Now()
	p := &model.Project{
		ProjectID: id, Name: name, Description: description, WorkDir: wd,
		Stories: []model.StorySummary{}, CreatedAt: now, UpdatedAt: now,
	}
	if err := WriteJSON(ProjectFile(wd), p); err != nil {
		return nil, model.Wrap(err, model.CodeInternal, "写入 project.json 失败")
	}
	s.registry.Projects = append(s.registry.Projects, entry)
	if err := WriteJSON(s.paths.Registry(), &s.registry); err != nil {
		return nil, model.Wrap(err, model.CodeInternal, "写入 registry.json 失败")
	}
	s.projects[id] = p
	return p, nil
}

// UpdateProject 仅允许改名称与简介。
// work_dir 一经绑定即锁定——既有 stories/ 全部以它为根，改路径会让历史产物整体失联（PRD FR-8.1c）。
func (s *Store) UpdateProject(id, name, description string) (*model.Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.projects[id]
	if !ok {
		return nil, model.Errf(model.CodeNotFound, "项目不存在：%s", id)
	}
	p.Name, p.Description, p.UpdatedAt = name, description, time.Now()
	if err := WriteJSON(ProjectFile(p.WorkDir), p); err != nil {
		return nil, model.Wrap(err, model.CodeInternal, "写入 project.json 失败")
	}
	return p, nil
}

// DeleteProject 的语义随工作目录归属而分叉：
//   - 自定义目录：只解除登记并删除本应用产生的 project.json 与 stories/，
//     目录内其它用户文件不动；
//   - 默认工作区：整目录删除。
func (s *Store) DeleteProject(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.projects[id]
	if !ok {
		return model.Errf(model.CodeNotFound, "项目不存在：%s", id)
	}
	custom := false
	for _, e := range s.registry.Projects {
		if e.ProjectID == id && e.WorkDir != "" {
			custom = true
		}
	}
	if custom {
		_ = os.Remove(ProjectFile(p.WorkDir))
		_ = os.RemoveAll(StoriesDir(p.WorkDir))
	} else {
		_ = os.RemoveAll(p.WorkDir)
	}
	kept := s.registry.Projects[:0]
	for _, e := range s.registry.Projects {
		if e.ProjectID != id {
			kept = append(kept, e)
		}
	}
	s.registry.Projects = kept
	delete(s.projects, id)
	return WriteJSON(s.paths.Registry(), &s.registry)
}
