package image

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"math/rand"
	"os"
	"path/filepath"
)

// Fake 生成白底黑线稿的占位 PNG。
// 刻意产出**真实图片文件**而非空文件：下游的合成阶段要读取并缩放它，
// 空文件会让冒烟"跑通"却掩盖真实链路的问题。
type Fake struct{}

func NewFake() *Fake { return &Fake{} }

func (f *Fake) ID() string { return "fake" }

func (f *Fake) GeneratePanel(ctx context.Context, req Request) (*Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	w, h := req.Width, req.Height
	if w <= 0 || h <= 0 {
		w, h = 768, 576
	}
	seed := req.Seed
	if seed == 0 {
		seed = rand.Int63n(1 << 20)
	}

	img := image.NewRGBA(image.Rect(0, 0, w, h))
	white := color.RGBA{242, 243, 245, 255}
	ink := color.RGBA{138, 143, 152, 255}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, white)
		}
	}
	// 画几个矩形与横线，模拟白板简笔画的构图
	rng := rand.New(rand.NewSource(seed))
	rect := func(x0, y0, x1, y1 int) {
		for x := x0; x <= x1; x++ {
			img.Set(x, y0, ink)
			img.Set(x, y1, ink)
		}
		for y := y0; y <= y1; y++ {
			img.Set(x0, y, ink)
			img.Set(x1, y, ink)
		}
	}
	rect(w/8, h/5, w/8+w/4, h/5+h/3)
	rect(w/2, h/4, w/2+w/5, h/4+h/5)
	for i := 0; i < 3; i++ {
		y := h*2/3 + i*12
		x1 := w/6 + rng.Intn(w/3)
		for x := w / 8; x < x1; x++ {
			img.Set(x, y, ink)
		}
	}

	if err := os.MkdirAll(filepath.Dir(req.OutPath), 0o755); err != nil {
		return nil, err
	}
	fh, err := os.Create(req.OutPath)
	if err != nil {
		return nil, err
	}
	defer fh.Close()
	if err := png.Encode(fh, img); err != nil {
		return nil, err
	}
	return &Result{Path: req.OutPath, SeedUsed: seed, Backend: "fake"}, nil
}
