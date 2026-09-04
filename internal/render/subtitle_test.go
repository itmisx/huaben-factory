package render

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWrap_按标点与字数折行(t *testing.T) {
	// 契约：单行放得下就不拆；只有行已够长（≥ 2/3 上限）时才在标点处断行。
	cases := []struct {
		text  string
		lines int
		first string
	}{
		{"短句。", 1, "短句。"},
		{"你有没有想过，植物是怎么吃饭的？", 1, "你有没有想过，植物是怎么吃饭的？"}, // 16 字，放得下就不拆
		{"你有没有想过植物是怎么吃饭的呢，答案其实藏在一片小小的叶子里面。", 2,
			"你有没有想过植物是怎么吃饭的呢，"}, // 逗号处已达 16 字，在此断行
		{strings.Repeat("字", 60), 2, ""}, // 超长截断到 maxLines
	}
	for _, c := range cases {
		got := wrap(c.text, 18, 2)
		if len(got) != c.lines {
			t.Errorf("wrap(%q) 得到 %d 行，期望 %d：%v", c.text, len(got), c.lines, got)
		}
		if c.first != "" && got[0] != c.first {
			t.Errorf("首行 = %q，期望 %q", got[0], c.first)
		}
	}
	// 截断后必须有省略号，否则用户不知道被截了
	long := wrap(strings.Repeat("字", 60), 18, 2)
	if !strings.HasSuffix(long[len(long)-1], "…") {
		t.Errorf("截断后末行应有省略号：%q", long[len(long)-1])
	}
}

func TestStrip_产出可解码的透明PNG(t *testing.T) {
	r, err := NewRenderer()
	if err != nil {
		t.Skipf("本机无可用中文字体：%v", err)
	}
	t.Logf("字体：%s", r.FontPath())

	dir := t.TempDir()
	out := filepath.Join(dir, "sub.png")
	st := DefaultStyle(1920)
	if err := r.Strip("阳光落在叶片上，故事就此开始。", out, st); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("产出的不是有效 PNG：%v", err)
	}
	b := img.Bounds()
	if b.Dx() != st.Width || b.Dy() != st.StripH {
		t.Errorf("尺寸 = %dx%d，期望 %dx%d", b.Dx(), b.Dy(), st.Width, st.StripH)
	}
	// 必须有不透明像素（文字），也必须有透明像素（背景）
	var opaque, clear int
	for y := b.Min.Y; y < b.Max.Y; y += 3 {
		for x := b.Min.X; x < b.Max.X; x += 3 {
			_, _, _, a := img.At(x, y).RGBA()
			if a > 0x8000 {
				opaque++
			} else if a == 0 {
				clear++
			}
		}
	}
	if opaque == 0 {
		t.Error("没有绘制出任何文字像素")
	}
	if clear == 0 {
		t.Error("背景应为透明，否则会挡住画面")
	}
	t.Logf("不透明像素 %d，透明像素 %d", opaque, clear)
}
