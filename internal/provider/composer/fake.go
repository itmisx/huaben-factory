package composer

import (
	"context"
	"os"
	"path/filepath"

	"huaben-factory/internal/model"
)

// Fake 让全链路冒烟不依赖 ffmpeg 与系统字体。
// 它写出一个占位文件而非真实视频——真实合成由 FFmpeg 实现覆盖，
// 两者分开测：冒烟验证编排，合成测试验证产物可播放。
type Fake struct{}

func NewFake() *Fake { return &Fake{} }

func (f *Fake) ID() string { return "fake" }

func (f *Fake) Compose(ctx context.Context, req Request, onProgress Progress) (*Result, error) {
	if req.Story == nil || req.Story.Storyboard == nil {
		return nil, model.Errf(model.CodeSchemaInvalid, "缺少故事板")
	}
	out := filepath.Join(req.Dir, "output", "project.mp4")
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return nil, err
	}
	for _, p := range []float64{0.25, 0.5, 0.75} {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		onProgress(p)
	}
	if err := os.WriteFile(out, []byte("fake mp4 placeholder\n"), 0o644); err != nil {
		return nil, err
	}
	onProgress(1)
	return &Result{Path: out, Engine: "fake"}, nil
}
