package store

import (
	"os"
	"path/filepath"
	"testing"

	"huaben-factory/internal/model"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	s := New(NewPathsAt(t.TempDir()))
	if err := s.Load(); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestCreateProject_默认工作区(t *testing.T) {
	s := newStore(t)
	p, err := s.CreateProject("p1", "科普系列", "面向中学生", "")
	if err != nil {
		t.Fatal(err)
	}
	if p.WorkDir != s.Paths().DefaultWorkDir("p1") {
		t.Errorf("空 workDir 应落在默认工作区，实际 %s", p.WorkDir)
	}
	if !Exists(ProjectFile(p.WorkDir)) {
		t.Error("project.json 未写入")
	}
	if !Exists(s.Paths().Registry()) {
		t.Error("registry.json 未写入")
	}
}

func TestLoad_重启后恢复(t *testing.T) {
	root := t.TempDir()
	s1 := New(NewPathsAt(root))
	if err := s1.Load(); err != nil {
		t.Fatal(err)
	}
	if _, err := s1.CreateProject("p1", "科普系列", "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s1.CreateStory("p1", "s1", "光合作用", "讲光合作用", ""); err != nil {
		t.Fatal(err)
	}

	s2 := New(NewPathsAt(root))
	if err := s2.Load(); err != nil {
		t.Fatal(err)
	}
	p, err := s2.Project("p1")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Stories) != 1 || p.Stories[0].Title != "光合作用" {
		t.Errorf("摘要未随项目恢复：%+v", p.Stories)
	}
	if p.Stories[0].Episode != 1 {
		t.Errorf("首话话次应为 1，实际 %d", p.Stories[0].Episode)
	}
}

func TestDeleteProject_自定义目录只清本应用产物(t *testing.T) {
	s := newStore(t)
	custom := t.TempDir()
	// 用户自己放在该目录里的文件
	userFile := filepath.Join(custom, "我的素材.txt")
	if err := os.WriteFile(userFile, []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateProject("p1", "科普系列", "", custom); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateStory("p1", "s1", "光合作用", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteProject("p1"); err != nil {
		t.Fatal(err)
	}
	if !Exists(userFile) {
		t.Error("用户自有文件被误删——自定义目录只应清理本应用产物")
	}
	if Exists(ProjectFile(custom)) {
		t.Error("project.json 应被删除")
	}
	if Exists(StoriesDir(custom)) {
		t.Error("stories/ 应被删除")
	}
}

func TestDeleteProject_默认工作区整目录删除(t *testing.T) {
	s := newStore(t)
	p, _ := s.CreateProject("p1", "科普系列", "", "")
	wd := p.WorkDir
	if err := s.DeleteProject("p1"); err != nil {
		t.Fatal(err)
	}
	if Exists(wd) {
		t.Error("默认工作区应整目录删除")
	}
}

func TestRebuildSummaries_自愈(t *testing.T) {
	s := newStore(t)
	p, _ := s.CreateProject("p1", "科普系列", "", "")
	for _, id := range []string{"s1", "s2", "s3"} {
		if _, err := s.CreateStory("p1", id, "故事"+id, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	// 人为破坏摘要：清空但磁盘上仍有 3 个故事
	p.Stories = nil
	if err := WriteJSON(ProjectFile(p.WorkDir), p); err != nil {
		t.Fatal(err)
	}
	if !s.SummariesStale("p1") {
		t.Fatal("应检测到摘要与磁盘不一致")
	}
	n, err := s.RebuildSummaries("p1")
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Errorf("应重建出 3 条摘要，实际 %d", n)
	}
	if s.SummariesStale("p1") {
		t.Error("重建后不应再报不一致")
	}
}

func TestStats_运行中与待修复口径(t *testing.T) {
	p := &model.Project{Stories: []model.StorySummary{
		{Status: model.StatusDone, HasOutput: true},
		{Status: model.StatusCompositing},
		{Status: model.StatusPartial},
		{Status: model.StatusFailed},
		{Status: model.StatusDraft},
	}}
	st := p.Stats()
	if st.Stories != 5 || st.WithVideo != 1 {
		t.Errorf("故事数/已成片 = %d/%d，期望 5/1", st.Stories, st.WithVideo)
	}
	// partial 是终态，计入待修复而非运行中
	if st.Running != 1 {
		t.Errorf("运行中应只含 compositing，实际 %d", st.Running)
	}
	if st.NeedsFix != 2 {
		t.Errorf("待修复应含 partial 与 failed，实际 %d", st.NeedsFix)
	}
}

func TestResetRunningStages_清理强杀残留(t *testing.T) {
	s := newStore(t)
	s.CreateProject("p1", "科普", "", "")
	st, _ := s.CreateStory("p1", "s1", "光合作用", "", "")
	st.Stages[model.StageImage] = model.StageRunning
	st.Status = model.StatusCompositing
	if err := s.SaveStory(st); err != nil {
		t.Fatal(err)
	}
	if err := s.ResetRunningStages("p1", "s1"); err != nil {
		t.Fatal(err)
	}
	got, _ := s.LoadStory("p1", "s1")
	if got.Stage(model.StageImage) != model.StagePending {
		t.Errorf("残留的 running 应被重置为 pending，实际 %s", got.Stage(model.StageImage))
	}
	if got.Running() {
		t.Error("重置后不应再报运行中")
	}
}
