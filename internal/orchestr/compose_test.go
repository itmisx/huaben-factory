package orchestr

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"huaben-factory/internal/ffbin"
	"huaben-factory/internal/model"
	composerprov "huaben-factory/internal/provider/composer"
	"huaben-factory/internal/store"
)

// 真实合成：fake 素材 + 真实 ffmpeg，产出可播放的 MP4。
// 这是端到端闭环的最后一环，也是唯一会真正调用外部二进制的测试。
func TestCompose_产出可播放的成片(t *testing.T) {
	ff := ffbin.Detect(context.Background(), "")
	if !ff.Found {
		t.Skip("本机未安装 ffmpeg")
	}
	comp, err := composerprov.NewFFmpeg(ff.FfmpegPath, ff.PickVideoEncoder())
	if err != nil {
		t.Skipf("合成器不可用（可能缺中文字体）：%v", err)
	}

	st, runner, rec := setup(t)
	prov := *runner.providers()
	prov.Composer = comp
	runner.SetProviders(prov)

	p, _ := st.CreateProject("p1", "科普系列", "", "")
	story, _ := st.CreateStory("p1", "s1", "光合作用是什么", "用白板漫画讲光合作用", "")
	story.Storyboard = &model.Storyboard{Version: 1, DurationTargetS: 18,
		AspectRatio: model.AspectLandscape, Style: model.StyleMono}
	st.SaveStory(story)

	if err := runner.Run("p1", "s1", RunRequest{}); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, runner, "s1")

	got, _ := st.LoadStory("p1", "s1")
	if got.Status != model.StatusDone {
		t.Fatalf("状态 = %s，期望 done；error = %s", got.Status, got.Error)
	}

	out := store.OutputFile(p.WorkDir, "s1")
	fi, err := os.Stat(out)
	if err != nil {
		t.Fatalf("未产出成片：%v", err)
	}
	if fi.Size() < 5000 {
		t.Errorf("成片体积仅 %d 字节，疑似空文件", fi.Size())
	}
	t.Logf("成片 %s（%.1f KB）", filepath.Base(out), float64(fi.Size())/1024)

	// 用 ffprobe 验证成片确实可解码，且音视频轨都在
	probe := func(args ...string) string {
		o, err := exec.Command(ff.FfprobePath, append([]string{"-v", "error"}, args...)...).Output()
		if err != nil {
			t.Fatalf("ffprobe 失败：%v", err)
		}
		return strings.TrimSpace(string(o))
	}
	dur, _ := strconv.ParseFloat(probe("-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1", out), 64)
	if dur < 5 {
		t.Errorf("成片时长 %.2fs 过短，时间轴可能被截断", dur)
	}
	streams := probe("-show_entries", "stream=codec_type",
		"-of", "default=noprint_wrappers=1:nokey=1", out)
	if !strings.Contains(streams, "video") {
		t.Error("成片缺少视频轨")
	}
	if !strings.Contains(streams, "audio") {
		t.Error("成片缺少音频轨——旧实现用 -shortest 时踩过这个坑")
	}
	t.Logf("时长 %.2fs，轨道：%s", dur, strings.ReplaceAll(streams, "\n", "+"))

	if rec.kinds["compose:done"] == 0 {
		t.Error("缺少合成完成事件")
	}
}
