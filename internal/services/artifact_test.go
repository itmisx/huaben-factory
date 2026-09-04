package services

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
