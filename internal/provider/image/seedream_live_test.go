package image

import (
	"context"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// 真实生图。需要 HBF_TEST_ARK_KEY，未设置则跳过。会产生按张计费。
func TestSeedream_真实生图(t *testing.T) {
	key := os.Getenv("HBF_TEST_ARK_KEY")
	if key == "" {
		t.Skip("未设置 HBF_TEST_ARK_KEY")
	}
	mdl := os.Getenv("HBF_TEST_SEEDREAM_MODEL")
	if mdl == "" {
		mdl = "doubao-seedream-3-0-t2i-250415"
	}
	base := os.Getenv("HBF_TEST_ARK_BASE")
	if base == "" {
		base = "https://ark.cn-beijing.volces.com/api/v3"
	}
	s := NewSeedream(key, base, mdl, "/images/generations")

	dir := os.Getenv("HBF_TEST_OUTDIR")
	if dir == "" {
		dir = t.TempDir()
	}
	out := filepath.Join(dir, "p01.png")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	start := time.Now()
	res, err := s.GeneratePanel(ctx, Request{
		PromptEN: "whiteboard doodle comic strip, black ink hand-drawn sketch on plain white background, " +
			"thin outline, simple cartoon shapes, no shading, no color, " +
			"a smiling cartoon sun peeking from the top right, a small plant sprout with two heart-shaped leaves, " +
			"no text, no words, no letters, no watermark",
		Width: 2560, Height: 1440, OutPath: out,
	})
	if err != nil {
		t.Fatalf("生图失败：%v", err)
	}
	elapsed := time.Since(start)

	fi, err := os.Stat(res.Path)
	if err != nil {
		t.Fatalf("产物不存在：%v", err)
	}
	t.Logf("模型 %s，耗时 %.1fs，体积 %.0f KB，seed=%d",
		mdl, elapsed.Seconds(), float64(fi.Size())/1024, res.SeedUsed)

	f, _ := os.Open(res.Path)
	defer f.Close()
	cfg, format, err := image.DecodeConfig(f)
	if err != nil {
		t.Fatalf("产物不是有效图像：%v", err)
	}
	t.Logf("格式 %s，尺寸 %dx%d", format, cfg.Width, cfg.Height)
	if res.SeedUsed == 0 {
		t.Error("未回传 seed，无法复现")
	}
}

// 探针必须不出图、不计费，且能把「凭据无效」与「模型不存在」分开报。
func TestSeedream_探针(t *testing.T) {
	key := os.Getenv("HBF_TEST_ARK_KEY")
	if key == "" {
		t.Skip("未设置 HBF_TEST_ARK_KEY")
	}
	mdl := os.Getenv("HBF_TEST_SEEDREAM_MODEL")
	if mdl == "" {
		mdl = "doubao-seedream-3-0-t2i-250415"
	}
	base := os.Getenv("HBF_TEST_ARK_BASE")
	if base == "" {
		base = "https://ark.cn-beijing.volces.com/api/v3"
	}
	ctx := context.Background()

	if err := NewSeedream(key, base, mdl, "").Probe(ctx); err != nil {
		t.Errorf("有效凭据应探通：%v", err)
	}
	if err := NewSeedream("ark-obviously-wrong", base, mdl, "").Probe(ctx); err == nil {
		t.Error("无效凭据应探测失败")
	}
	if err := NewSeedream(key, base, "no-such-model-xyz", "").Probe(ctx); err == nil {
		t.Error("不存在的模型应探测失败")
	}
}
