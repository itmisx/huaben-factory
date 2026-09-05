package orchestr

import (
	"context"
	"image/png"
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

// 补边颜色跟着画风走，用真实 ffmpeg 端到端验证。
//
// padColor 的单测只证明它自己返回对了，证明不了那个值真的接进了 filter 串。
// 这里把分镜做成方图、成片做成 16:9，逼出左右两道补边，再解出首帧看边上那一列
// 到底是什么颜色——这是唯一能确认整条线接通的办法。
//
// 之所以在意：全彩档存在的理由就是「白底在手机端会让平台叠的点赞、评论图标
// 看不清」，补边若仍是白的，等于把这个问题从画面中央搬到画面边上。
func TestCompose_补边颜色随画风(t *testing.T) {
	ff := ffbin.Detect(context.Background(), "")
	if !ff.Found {
		t.Skip("本机未安装 ffmpeg")
	}
	comp, err := composerprov.NewFFmpeg(ff.FfmpegPath, ff.PickVideoEncoder())
	if err != nil {
		t.Skipf("合成器不可用（可能缺中文字体）：%v", err)
	}

	cases := []struct {
		style   string
		wantMax uint8 // 补边像素各通道的上界
		wantMin uint8 // 下界
		desc    string
	}{
		{model.StyleMono, 255, 200, "白板档补白边"},
		{model.StyleFull, 60, 0, "全彩档补黑边"},
	}

	for _, c := range cases {
		t.Run(c.desc, func(t *testing.T) {
			st, runner, _ := setup(t)
			prov := *runner.providers()
			prov.Composer = comp
			// 方形分镜进 16:9 成片，必然在左右补边
			prov.Render = Render{PanelW: 512, PanelH: 512, VideoW: 640, VideoH: 360, FPS: 12}
			runner.SetProviders(prov)

			p, _ := st.CreateProject("p1", "科普", "", "")
			story, _ := st.CreateStory("p1", "s1", "光合作用", "命题", "")
			story.Storyboard = &model.Storyboard{Version: 1, DurationTargetS: 18,
				AspectRatio: model.AspectLandscape, Style: c.style}
			st.SaveStory(story)

			if err := runner.Run("p1", "s1", RunRequest{}); err != nil {
				t.Fatal(err)
			}
			waitIdle(t, runner, "s1")

			got, _ := st.LoadStory("p1", "s1")
			if got.Status != model.StatusDone {
				t.Fatalf("状态 = %s；error = %s", got.Status, got.Error)
			}

			frame := filepath.Join(t.TempDir(), "frame.png")
			cmd := exec.Command(ff.FfmpegPath, "-y", "-loglevel", "error",
				"-ss", "1", "-i", store.OutputFile(p.WorkDir, "s1"),
				"-frames:v", "1", frame)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("抽帧失败：%v\n%s", err, out)
			}

			r, g, b := cornerPixel(t, frame)
			t.Logf("%s：左上角像素 = (%d, %d, %d)", c.desc, r, g, b)
			for _, v := range []uint8{r, g, b} {
				if v > c.wantMax || v < c.wantMin {
					t.Errorf("%s：补边像素 (%d,%d,%d) 超出 [%d, %d]",
						c.desc, r, g, b, c.wantMin, c.wantMax)
					break
				}
			}
		})
	}
}

// cornerPixel 取左上角稍微内缩一点的像素——正贴边容易被编码器的色度取样带偏。
func cornerPixel(t *testing.T, path string) (uint8, uint8, uint8) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := img.At(4, img.Bounds().Dy()/2).RGBA()
	return uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)
}
