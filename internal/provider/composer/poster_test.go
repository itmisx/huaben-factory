package composer

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"

	"huaben-factory/internal/ffbin"
)

// makeFadeVideo 造一段和成片同构的素材：亮底 + 0.2s 淡入。
// 第 0 帧因此是纯黑的——这正是封面「看起来没生成」的根因。
func makeFadeVideo(t *testing.T, bin, out string) {
	t.Helper()
	cmd := exec.Command(bin, "-y", "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "color=c=white:s=320x240:r=30:d=3",
		"-vf", "fade=t=in:st=0:d=0.2", "-pix_fmt", "yuv420p", out)
	if o, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("造测试成片失败：%v\n%s", err, o)
	}
}

func ffmpegOrSkip(t *testing.T) string {
	t.Helper()
	bin := ffbin.Detect(context.Background(), "").FfmpegPath
	if bin == "" {
		t.Skip("本机无 ffmpeg")
	}
	return bin
}

// 回归：ExtractPoster 曾固定取 -ss 0，落在淡入的纯黑帧上，
// 于是封面功能上线后用户仍然「看不到封面」。
func TestExtractPoster_跳过淡入的黑帧(t *testing.T) {
	bin := ffmpegOrSkip(t)
	dir := t.TempDir()
	video := filepath.Join(dir, "in.mp4")
	makeFadeVideo(t, bin, video)

	out := filepath.Join(dir, "sub", "poster.jpg") // 顺带验证会自建目录
	if err := ExtractPoster(context.Background(), bin, video, out); err != nil {
		t.Fatalf("抽帧失败：%v", err)
	}
	if NearlyBlack(out) {
		t.Error("封面仍是黑帧——淡入没有被跳过")
	}
}

// 对照：仍固定取第 0 帧的话，拿到的就是黑图。
// 这条把「候选时间点」这个设计钉住，避免日后有人改回 -ss 0。
func TestGrabFrame_第0帧确实是黑的(t *testing.T) {
	bin := ffmpegOrSkip(t)
	dir := t.TempDir()
	video := filepath.Join(dir, "in.mp4")
	makeFadeVideo(t, bin, video)

	out := filepath.Join(dir, "f0.jpg")
	if err := grabFrame(context.Background(), bin, video, out, "0"); err != nil {
		t.Fatalf("抽帧失败：%v", err)
	}
	if !NearlyBlack(out) {
		t.Skip("本机 ffmpeg 的定位行为不同，前提不成立")
	}
}

func TestNearlyBlack_亮图不判黑(t *testing.T) {
	bin := ffmpegOrSkip(t)
	dir := t.TempDir()
	out := filepath.Join(dir, "white.jpg")
	cmd := exec.Command(bin, "-y", "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "color=c=white:s=64x64:d=1", "-frames:v", "1", out)
	if o, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("造白图失败：%v\n%s", err, o)
	}
	if NearlyBlack(out) {
		t.Error("纯白被判成了黑")
	}
}

func TestNearlyBlack_读不出按不黑处理(t *testing.T) {
	if NearlyBlack(filepath.Join(t.TempDir(), "nope.jpg")) {
		t.Error("不存在的文件不该判黑——判黑只用于挑候选")
	}
}
