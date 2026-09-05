package services

import (
	"context"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"huaben-factory/internal/ffbin"
	"huaben-factory/internal/store"
)

func TestParseArtifactPath(t *testing.T) {
	cases := []struct {
		in, pid, sid, rel string
		ok                bool
	}{
		{"/artifacts/p1/s1/panels/p03.png", "p1", "s1", "panels/p03.png", true},
		{"artifacts/p1/s1/output/project.mp4", "p1", "s1", "output/project.mp4", true},
		{"/artifacts/p1/s1/a/b/c.png", "p1", "s1", "a/b/c.png", true},
		{"/artifacts/p1/s1", "", "", "", false},
		{"/artifacts/p1", "", "", "", false},
		{"/artifacts/", "", "", "", false},
	}
	for _, c := range cases {
		pid, sid, rel, ok := parseArtifactPath(c.in)
		if ok != c.ok || pid != c.pid || sid != c.sid || rel != c.rel {
			t.Errorf("parseArtifactPath(%q) = %q,%q,%q,%v；期望 %q,%q,%q,%v",
				c.in, pid, sid, rel, ok, c.pid, c.sid, c.rel, c.ok)
		}
	}
}

// safeJoin 的契约是「规范化并收敛」而非「拒绝」：
// filepath.Clean("/"+rel) 先消解 ..，因此任何输入的结果都落在 base 内。
// 越界的路径不会报错，而是被折回 base 后由调用方 404。
func TestSafeJoin_任何输入都不越界(t *testing.T) {
	base := filepath.Join(os.TempDir(), "work", "stories", "s1")
	hostile := []string{
		"../../../etc/passwd",
		"panels/../../../../etc/passwd",
		"..",
		"../s2/story.json",
		"/etc/passwd",
		"panels/./../../x",
	}
	for _, rel := range hostile {
		got, ok := safeJoin(base, rel)
		if !ok {
			continue // 拒绝也是可接受的结果
		}
		if got != base && !strings.HasPrefix(got, base+string(os.PathSeparator)) {
			t.Errorf("safeJoin(%q) = %q，逃出了 base %q", rel, got, base)
		}
	}
}

func TestSafeJoin_正常路径原样保留(t *testing.T) {
	base := filepath.Join(os.TempDir(), "work", "stories", "s1")
	for _, rel := range []string{"panels/p01.png", "output/project.mp4", "audio/a.wav"} {
		got, ok := safeJoin(base, rel)
		if !ok {
			t.Fatalf("safeJoin(%q) 不应被拒绝", rel)
		}
		if want := filepath.Join(base, rel); got != want {
			t.Errorf("safeJoin(%q) = %q，期望 %q", rel, got, want)
		}
	}
}

// 封面按需补生成：老成片目录里没有 poster.jpg，读取时应就地抽一帧，
// 而不是让用户重跑整条流水线。
func TestEnsurePoster_只认封面路径(t *testing.T) {
	a := &ArtifactService{deps: &Deps{}}
	dir := t.TempDir()
	// 即使成片就在旁边，其他相对路径也不该触发任何副作用
	if err := os.MkdirAll(filepath.Join(dir, "output"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "output", "project.mp4"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"panels/p01.png", "output/project.mp4", "output/poster.png"} {
		if a.ensurePoster(context.Background(), dir, rel) {
			t.Errorf("rel=%q 不该走补生成", rel)
		}
	}
}

func TestEnsurePoster_无成片时不生成(t *testing.T) {
	a := &ArtifactService{deps: &Deps{}}
	dir := t.TempDir()
	if a.ensurePoster(context.Background(), dir, posterRel) {
		t.Error("成片不存在时不该声称补生成成功")
	}
	if _, err := os.Stat(filepath.Join(dir, posterRel)); err == nil {
		t.Error("不该留下空封面文件")
	}
}

func TestEnsurePoster_从既有成片补出封面(t *testing.T) {
	bin := ffbin.Detect(context.Background(), "").FfmpegPath
	if bin == "" {
		t.Skip("本机无 ffmpeg")
	}
	dir := t.TempDir()
	video := filepath.Join(dir, filepath.FromSlash(videoRel))
	if err := os.MkdirAll(filepath.Dir(video), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "-y", "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "testsrc=size=320x240:rate=10:duration=1",
		"-pix_fmt", "yuv420p", video)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("造测试成片失败：%v\n%s", err, out)
	}

	a := &ArtifactService{deps: &Deps{}}
	if !a.ensurePoster(context.Background(), dir, posterRel) {
		t.Fatal("应能从既有成片补出封面")
	}
	fi, err := os.Stat(filepath.Join(dir, filepath.FromSlash(posterRel)))
	if err != nil {
		t.Fatalf("封面未落盘：%v", err)
	}
	if fi.Size() == 0 {
		t.Error("封面为空文件")
	}
}

// 重新合成是原地覆盖，前端只能靠给 URL 加 ?v=N 来换 src。
// 这条测试保证加了查询串之后素材仍然取得到——路由若把 ?v=1 当成路径的一部分，
// 结果不是「封面不刷新」而是整个播放器 404，比原来的问题更糟。
func TestServeHTTP_查询串不影响取素材(t *testing.T) {
	deps := newTestDeps(t)
	p, err := deps.Store.CreateProject("p1", "科普", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := deps.Store.CreateStory("p1", "s1", "标题", "命题", ""); err != nil {
		t.Fatal(err)
	}

	dir := store.StoryDir(p.WorkDir, "s1")
	rel := "panels/p01.png"
	full := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	want := []byte("not really a png")
	if err := os.WriteFile(full, want, 0o644); err != nil {
		t.Fatal(err)
	}

	a := NewArtifactService(deps)
	for _, url := range []string{
		"/artifacts/p1/s1/" + rel,
		"/artifacts/p1/s1/" + rel + "?v=0",
		"/artifacts/p1/s1/" + rel + "?v=7",
	} {
		rec := httptest.NewRecorder()
		a.ServeHTTP(rec, httptest.NewRequest("GET", url, nil))
		if rec.Code != 200 {
			t.Errorf("%s：状态码 = %d，期望 200", url, rec.Code)
			continue
		}
		if got := rec.Body.String(); got != string(want) {
			t.Errorf("%s：内容 = %q，期望 %q", url, got, want)
		}
	}
}
