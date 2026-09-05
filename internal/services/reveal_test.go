package services

import (
	"path/filepath"
	"strings"
	"testing"

	"huaben-factory/internal/store"
)

// 「在文件夹中显示」曾把相对路径直接交给 open(1)，被按应用自身的工作目录
// 解析，点了毫无反应且没有报错。路径必须在 Go 侧按故事目录拼成绝对路径。
func TestRevealInFolder_拒绝相对路径(t *testing.T) {
	s := NewSystemServiceLazy(nil)
	err := s.RevealInFolder("verify/output/project.mp4")
	if err == nil {
		t.Fatal("相对路径应被拒绝，否则失败会被静默吞掉")
	}
	if !strings.Contains(err.Error(), "绝对路径") {
		t.Errorf("报错应点明缺的是绝对路径：%v", err)
	}
}

func TestRevealInFolder_拒绝不存在的路径(t *testing.T) {
	s := NewSystemServiceLazy(nil)
	miss := filepath.Join(t.TempDir(), "no-such-file.mp4")
	if err := s.RevealInFolder(miss); err == nil {
		t.Error("不存在的路径应被拒绝")
	}
}

// 产物路径不得逃出故事目录。
func TestRevealArtifact_拒绝路径穿越(t *testing.T) {
	st := store.New(store.NewPathsAt(t.TempDir()))
	if err := st.Load(); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateProject("p1", "科普系列", "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateStory("p1", "s1", "标题", "命题", ""); err != nil {
		t.Fatal(err)
	}
	svc := NewStoryService(NewDeps(st, nil, nil, nil))
	if err := svc.RevealArtifact("p1", "s1", "../../../etc/passwd"); err == nil {
		t.Error("穿越出故事目录的路径应被拒绝")
	}
}
