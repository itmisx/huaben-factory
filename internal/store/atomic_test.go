package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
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

// ── rename 重试 ──────────────────────────────────────────────
//
// 真实故障（Windows 上杀软/索引器短暂持有句柄导致 MoveFileEx 失败）在 macOS 上
// 无法复现，因此靠 osRename / renameTransient 两个注入点来验证重试逻辑本身。

// stubRename 替换真实 rename，前 failN 次返回 err，之后正常。
func stubRename(t *testing.T, failN int, err error) *int {
	t.Helper()
	calls := 0
	real := osRename
	osRename = func(from, to string) error {
		calls++
		if calls <= failN {
			return err
		}
		return real(from, to)
	}
	t.Cleanup(func() { osRename = real })
	return &calls
}

// 把所有错误都当成可重试的占用错误
func stubAllTransient(t *testing.T) {
	t.Helper()
	old := renameTransient
	renameTransient = func(error) bool { return true }
	t.Cleanup(func() { renameTransient = old })
}

func TestWriteAtomic_占用错误退避后成功(t *testing.T) {
	stubAllTransient(t)
	calls := stubRename(t, 2, errors.New("sharing violation"))

	path := filepath.Join(t.TempDir(), "story.json")
	if err := WriteJSON(path, map[string]string{"title": "熊猫"}); err != nil {
		t.Fatalf("重试后仍失败：%v", err)
	}
	if *calls != 3 {
		t.Errorf("rename 调用 %d 次，期望 3（失败 2 次后成功）", *calls)
	}
	var got map[string]string
	if err := ReadJSON(path, &got); err != nil || got["title"] != "熊猫" {
		t.Errorf("内容不对：%v %v", got, err)
	}
}

func TestWriteAtomic_重试耗尽要透出原始错误(t *testing.T) {
	stubAllTransient(t)
	sentinel := errors.New("Access is denied.")
	calls := stubRename(t, 1<<30, sentinel)

	dir := t.TempDir()
	err := WriteJSON(filepath.Join(dir, "story.json"), map[string]string{"a": "b"})
	// errno 必须原样透出，否则排查时看不出是哪一种占用
	if !errors.Is(err, sentinel) {
		t.Errorf("错误被吞掉或改写了：%v", err)
	}
	if want := len(renameBackoff) + 1; *calls != want {
		t.Errorf("rename 调用 %d 次，期望 %d（首次 + %d 次退避）", *calls, want, len(renameBackoff))
	}
	// 失败后不该留下临时文件
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), ".tmp-") {
			t.Errorf("残留临时文件：%s", e.Name())
		}
	}
}

// 这条是最重要的回归守卫：防止日后有人把分类器简化成无差别重试，
// 那会让真正的权限错误干等 630ms 才报错。
func TestWriteAtomic_非占用错误不重试(t *testing.T) {
	old := renameTransient
	renameTransient = func(error) bool { return false }
	t.Cleanup(func() { renameTransient = old })
	calls := stubRename(t, 1<<30, errors.New("no space left on device"))

	_ = WriteJSON(filepath.Join(t.TempDir(), "story.json"), map[string]string{"a": "b"})
	if *calls != 1 {
		t.Errorf("rename 调用 %d 次，非占用错误必须只调 1 次", *calls)
	}
}

func TestWriteAtomic_并发写同一文件(t *testing.T) {
	path := filepath.Join(t.TempDir(), "story.json")
	if err := WriteJSON(path, map[string]int{"n": 0}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				if err := WriteJSON(path, map[string]int{"n": g*100 + i}); err != nil {
					t.Errorf("并发写失败：%v", err)
					return
				}
			}
		}(g)
	}
	// 读侧：任何时刻要么读到完整 JSON，要么文件不存在，绝不能是半截
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 300; i++ {
			var got map[string]int
			if err := ReadJSON(path, &got); err != nil && !IsNotExist(err) {
				t.Errorf("读到了半截内容：%v", err)
				return
			}
		}
	}()
	wg.Wait()
	<-done
}

// 「读不出来」与「读到了但内容非法」必须分得开。
//
// 先前二者都从 ReadJSON 原样返回，LoadStory 一律报「story.json 解析失败」。
// Windows 上一次瞬时的文件占用于是被说成数据损坏——用户看到分镜内容完好，
// 却收到一条说文件坏了的报错，无从判断该不该重跑。
func TestReadJSON_区分读失败与解析失败(t *testing.T) {
	dir := t.TempDir()

	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte("{不是 JSON"), 0o644); err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	err := ReadJSON(bad, &v)
	if err == nil {
		t.Fatal("非法内容应当报错")
	}
	if !IsParseError(err) {
		t.Errorf("内容非法应判为 ParseError，实得 %T：%v", err, err)
	}

	// 不存在：既不是 ParseError，也要能被 IsNotExist 认出来
	err = ReadJSON(filepath.Join(dir, "nope.json"), &v)
	if IsParseError(err) {
		t.Error("文件不存在不该判为 ParseError")
	}
	if !IsNotExist(err) {
		t.Errorf("文件不存在应可被 IsNotExist 认出，实得 %v", err)
	}
}

// 读取要对瞬时占用退避重试，与 rename 同因。
// 用注入的接缝在 macOS 上也能测到——真实故障只在 Windows 发生。
func TestReadJSON_瞬时占用会重试(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.json")
	if err := WriteJSON(path, map[string]string{"k": "v"}); err != nil {
		t.Fatal(err)
	}

	calls := 0
	real := osReadFile
	osReadFile = func(p string) ([]byte, error) {
		calls++
		if calls <= 2 {
			return nil, errors.New("被占用")
		}
		return real(p)
	}
	renameTransient = func(error) bool { return true }
	t.Cleanup(func() {
		osReadFile = real
		renameTransient = isTransientRename
	})

	var v map[string]string
	if err := ReadJSON(path, &v); err != nil {
		t.Fatalf("重试后应当成功，实得 %v", err)
	}
	if calls != 3 {
		t.Errorf("应重试到第 3 次才成功，实际调用 %d 次", calls)
	}
	if v["k"] != "v" {
		t.Errorf("内容错了：%v", v)
	}
}

// 不可重试的失败要立刻返回，不能干等满整轮退避。
func TestReadJSON_不可重试的失败不退避(t *testing.T) {
	calls := 0
	real := osReadFile
	osReadFile = func(string) ([]byte, error) {
		calls++
		return nil, errors.New("权限不足")
	}
	renameTransient = func(error) bool { return false }
	t.Cleanup(func() {
		osReadFile = real
		renameTransient = isTransientRename
	})

	var v map[string]string
	if err := ReadJSON("whatever", &v); err == nil {
		t.Fatal("期望报错")
	}
	if calls != 1 {
		t.Errorf("不可重试的失败应只调用 1 次，实际 %d 次", calls)
	}
}
