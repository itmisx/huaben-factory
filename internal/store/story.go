package store

import (
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"huaben-factory/internal/model"
)

// storyLock 为每个故事取一把读写锁，保证 story.json 的"读—改—写"不丢更新，
// 同时让并发的读不与写撞车（见 LoadStory 的说明）。
func (s *Store) storyLock(workDir, storyID string) *sync.RWMutex {
	key := workDir + "\x00" + storyID
	s.storyMu.Lock()
	defer s.storyMu.Unlock()
	if m, ok := s.locks[key]; ok {
		return m
	}
	m := &sync.RWMutex{}
	s.locks[key] = m
	return m
}

// LoadStory 读取权威状态。只有进入工作台时才调用——
// story.json 内嵌完整 storyboard，列表场景一律走项目内的摘要缓存。
func (s *Store) LoadStory(projectID, storyID string) (*model.Story, error) {
	p, err := s.Project(projectID)
	if err != nil {
		return nil, err
	}
	// 读也要上锁。此前只有写加锁，而读写并发是常态：一个阶段刚结束、界面
	// 回来重新拉一次故事的同时，编排器正在写下一个阶段的状态。类 Unix 上
	// rename 对已打开的句柄无感，读到的必是完整的旧内容或新内容；Windows 上
	// MoveFileEx 与并发的 ReadFile 会互相撞，于是一次本该无声的重拉变成了报错。
	lock := s.storyLock(p.WorkDir, storyID)
	lock.RLock()
	defer lock.RUnlock()

	var st model.Story
	if err := ReadJSON(StoryFile(p.WorkDir, storyID), &st); err != nil {
		if IsNotExist(err) {
			return nil, model.Errf(model.CodeNotFound, "故事不存在：%s", storyID)
		}
		// 「读不出来」与「读到了但内容非法」要分开说：前者多半是占用或权限，
		// 数据本身好好的；后者才是文件真坏了。混成一句「解析失败」会把
		// 一次瞬时占用报成数据损坏，排查方向直接跑偏。
		if IsParseError(err) {
			return nil, model.Wrap(err, model.CodeInternal, "story.json 内容不是合法 JSON")
		}
		return nil, model.Wrap(err, model.CodeInternal, "读取 story.json 失败")
	}
	if st.Stages == nil {
		st.Stages = model.NewStages()
	}
	// 旧故事里角色形象分 appearance_cn / appearance_en 两个字段，回填到合并后的字段
	st.Storyboard.Normalize()
	return &st, nil
}

// SaveStory 落盘权威状态并同步项目内的摘要。两者在同一次调用内完成，避免摘要漂移。
func (s *Store) SaveStory(st *model.Story) error {
	p, err := s.Project(st.ProjectID)
	if err != nil {
		return err
	}
	lock := s.storyLock(p.WorkDir, st.StoryID)
	lock.Lock()
	defer lock.Unlock()

	st.UpdatedAt = time.Now()
	if err := WriteJSON(StoryFile(p.WorkDir, st.StoryID), st); err != nil {
		return model.Wrap(err, model.CodeInternal, "写入 story.json 失败")
	}
	// storyboard.json 是 M2 的原始产出，单独留一份便于手工查看与二次编辑
	if st.Storyboard != nil {
		_ = WriteJSON(StoryboardFile(p.WorkDir, st.StoryID), st.Storyboard)
	}
	return s.syncSummary(p, st)
}

// syncSummary 更新项目内的故事摘要。调用方须已持有该故事的锁。
func (s *Store) syncSummary(p *model.Project, st *model.Story) error {
	sum := model.SummaryOf(st, Exists(OutputFile(p.WorkDir, st.StoryID)))

	s.mu.Lock()
	defer s.mu.Unlock()
	replaced := false
	for i := range p.Stories {
		if p.Stories[i].StoryID == st.StoryID {
			p.Stories[i] = sum
			replaced = true
			break
		}
	}
	if !replaced {
		p.Stories = append(p.Stories, sum)
	}
	sort.Slice(p.Stories, func(i, j int) bool { return p.Stories[i].Episode < p.Stories[j].Episode })
	p.UpdatedAt = time.Now()
	return WriteJSON(ProjectFile(p.WorkDir), p)
}

// CreateStory 建目录骨架并落初始状态。
func (s *Store) CreateStory(projectID, storyID, title, topic, script string) (*model.Story, error) {
	p, err := s.Project(projectID)
	if err != nil {
		return nil, err
	}
	dir := StoryDir(p.WorkDir, storyID)
	for _, sub := range StorySubdirs() {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			return nil, model.Wrap(err, model.CodeInternal, "无法创建故事目录")
		}
	}
	now := time.Now()
	st := &model.Story{
		ProjectID: projectID, StoryID: storyID, Title: title,
		Episode: p.NextEpisode(), Topic: topic, Script: script,
		Status: model.StatusDraft, Stages: model.NewStages(),
		CreatedAt: now, UpdatedAt: now,
	}
	if err := s.SaveStory(st); err != nil {
		return nil, err
	}
	return st, nil
}

// DeleteStory 递归删除故事目录；同项目其它故事不受影响。
func (s *Store) DeleteStory(projectID, storyID string) error {
	p, err := s.Project(projectID)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(StoryDir(p.WorkDir, storyID)); err != nil {
		return model.Wrap(err, model.CodeInternal, "删除故事目录失败")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := p.Stories[:0]
	for _, x := range p.Stories {
		if x.StoryID != storyID {
			kept = append(kept, x)
		}
	}
	p.Stories = kept
	p.UpdatedAt = time.Now()
	return WriteJSON(ProjectFile(p.WorkDir), p)
}

// RebuildSummaries 扫描 stories/ 重建摘要缓存。
// 摘要是缓存不是权威——条目数与实际子目录不符、或 project.json 损坏时据此自愈。
// 返回重建出的条目数。
func (s *Store) RebuildSummaries(projectID string) (int, error) {
	p, err := s.Project(projectID)
	if err != nil {
		return 0, err
	}
	ents, err := os.ReadDir(StoriesDir(p.WorkDir))
	if err != nil {
		if IsNotExist(err) {
			return 0, nil
		}
		return 0, model.Wrap(err, model.CodeInternal, "无法读取 stories 目录")
	}
	var sums []model.StorySummary
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		var st model.Story
		if err := ReadJSON(StoryFile(p.WorkDir, e.Name()), &st); err != nil {
			continue // 单个故事坏了不影响其余
		}
		sums = append(sums, model.SummaryOf(&st, Exists(OutputFile(p.WorkDir, e.Name()))))
	}
	sort.Slice(sums, func(i, j int) bool { return sums[i].Episode < sums[j].Episode })

	s.mu.Lock()
	defer s.mu.Unlock()
	p.Stories = sums
	p.UpdatedAt = time.Now()
	return len(sums), WriteJSON(ProjectFile(p.WorkDir), p)
}

// SummariesStale 判断摘要与磁盘是否已经不一致，用于启动时决定是否自愈。
func (s *Store) SummariesStale(projectID string) bool {
	p, err := s.Project(projectID)
	if err != nil {
		return false
	}
	ents, err := os.ReadDir(StoriesDir(p.WorkDir))
	if err != nil {
		return false
	}
	n := 0
	for _, e := range ents {
		if e.IsDir() {
			n++
		}
	}
	return n != len(p.Stories)
}

// ResetRunningStages 把残留的 running 阶段重置为 pending。
// 进程被强杀时锁已释放但状态还停在 running，启动时必须清理，否则该故事永远显示"运行中"。
func (s *Store) ResetRunningStages(projectID, storyID string) error {
	st, err := s.LoadStory(projectID, storyID)
	if err != nil {
		return err
	}
	dirty := false
	for _, name := range model.StageOrder {
		if st.Stage(name) == model.StageRunning {
			st.Stages[name] = model.StagePending
			dirty = true
		}
	}
	if !dirty {
		return nil
	}
	if st.Status == model.StatusCompositing {
		st.Status = model.StatusTimingReady
	}
	return s.SaveStory(st)
}
