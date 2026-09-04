package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteAtomic_覆盖已有文件(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.json")

	if err := WriteJSON(p, map[string]int{"v": 1}); err != nil {
		t.Fatal(err)
	}
	if err := WriteJSON(p, map[string]int{"v": 2}); err != nil {
		t.Fatal(err)
	}
	var got map[string]int
	if err := ReadJSON(p, &got); err != nil {
		t.Fatal(err)
	}
	if got["v"] != 2 {
		t.Errorf("期望覆盖为 2，实际 %d", got["v"])
	}
}

func TestWriteAtomic_不留临时文件(t *testing.T) {
	dir := t.TempDir()
	if err := WriteJSON(filepath.Join(dir, "a.json"), map[string]int{"v": 1}); err != nil {
		t.Fatal(err)
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(ents) != 1 || ents[0].Name() != "a.json" {
		var names []string
		for _, e := range ents {
			names = append(names, e.Name())
		}
		t.Errorf("目录应只剩目标文件，实际 %v", names)
	}
}

func TestWriteAtomic_自动建父目录(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "x", "y", "a.json")
	if err := WriteJSON(p, map[string]int{"v": 1}); err != nil {
		t.Fatal(err)
	}
	if !Exists(p) {
		t.Error("父目录应被自动创建")
	}
}

func TestReadJSON_区分不存在与损坏(t *testing.T) {
	dir := t.TempDir()
	var v map[string]int

	err := ReadJSON(filepath.Join(dir, "missing.json"), &v)
	if !IsNotExist(err) {
		t.Errorf("不存在的文件应返回 fs.ErrNotExist，实际 %v", err)
	}

	bad := filepath.Join(dir, "bad.json")
	os.WriteFile(bad, []byte("{ not json"), 0o644)
	err = ReadJSON(bad, &v)
	if err == nil || IsNotExist(err) {
		t.Errorf("损坏的文件应返回解析错误而非 NotExist，实际 %v", err)
	}
}
