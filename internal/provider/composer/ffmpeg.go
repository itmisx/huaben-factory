package composer

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"huaben-factory/internal/model"
	"huaben-factory/internal/render"
)

// FFmpeg 用**单遍 filter_complex** 出片：
// 图序列 concat → 字幕位图 overlay（按时间区间启用）→ 多轨音频 adelay+amix。
//
// 旧项目是「逐子段编码成 .ts 再 concat」，磁盘与时间开销都大；这里一次编码完成。
type FFmpeg struct {
	Bin      string // ffmpeg 可执行文件
	Encoder  string // 由 ffbin.PickVideoEncoder 选出，不能假设 libx264 一定在
	renderer *render.Renderer
}

func NewFFmpeg(bin, encoder string) (*FFmpeg, error) {
	r, err := render.NewRenderer()
	if err != nil {
		return nil, err
	}
	return &FFmpeg{Bin: bin, Encoder: encoder, renderer: r}, nil
}

func (f *FFmpeg) ID() string { return "ffmpeg" }

// sub 是一条待叠加的字幕。
type sub struct {
	path       string
	start, end float64
}

func (f *FFmpeg) Compose(ctx context.Context, req Request, onProgress Progress) (*Result, error) {
	sb := req.Story.Storyboard
	if sb == nil || len(sb.Panels) == 0 {
		return nil, model.Errf(model.CodeSchemaInvalid, "缺少故事板或分镜为空")
	}
	if f.Encoder == "" {
		return nil, model.Errf(model.CodeFfmpegFailed, "未找到可用的视频编码器")
	}

	tmp := filepath.Join(req.Dir, "output", ".tmp")
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)

	// ── 收集输入 ──
	type panelIn struct {
		path string
		dur  float64
	}
	var panels []panelIn
	var total float64
	for i := range sb.Panels {
		p := &sb.Panels[i]
		if p.ImageFile == "" {
			continue
		}
		d := 3.0
		if p.ShowDurationS != nil {
			d = *p.ShowDurationS
		}
		panels = append(panels, panelIn{filepath.Join(req.Dir, p.ImageFile), d})
		total += d
	}
	if len(panels) == 0 {
		return nil, model.Errf(model.CodeSchemaInvalid, "没有任何可用的分镜画面")
	}
	total += render.LeadPad // 片头留白已计入首格 start，这里补足尾部

	var subs []sub
	if req.BurnSubs {
		st := render.DefaultStyle(req.Width)
		n := 0
		for _, p := range sb.Panels {
			for _, l := range p.Lines {
				if l.StartS == nil || l.DurationS == nil || l.Text == "" {
					continue
				}
				out := filepath.Join(tmp, fmt.Sprintf("sub_%03d.png", n))
				label := l.Text
				if c := sb.Character(l.Speaker); c != nil {
					label = c.Name + "：" + l.Text
				}
				if err := f.renderer.Strip(label, out, st); err != nil {
					return nil, err
				}
				subs = append(subs, sub{out, *l.StartS, *l.StartS + *l.DurationS})
				n++
			}
		}
	}

	type audioIn struct {
		path  string
		start float64
	}
	var audios []audioIn
	for _, p := range sb.Panels {
		for _, l := range p.Lines {
			if l.AudioFile == "" || l.StartS == nil {
				continue
			}
			ap := filepath.Join(req.Dir, l.AudioFile)
			if _, err := os.Stat(ap); err == nil {
				audios = append(audios, audioIn{ap, *l.StartS})
			}
		}
	}

	// ── 构造命令 ──
	out := filepath.Join(req.Dir, "output", "project.mp4")
	args := []string{"-y", "-hide_banner", "-loglevel", "error", "-progress", "pipe:1", "-nostats"}
	for _, p := range panels {
		args = append(args, "-loop", "1", "-t", ftoa(p.dur), "-i", p.path)
	}
	for _, s := range subs {
		// 不设 -t：显示区间完全交给 overlay 的 enable，
		// 否则输入提前 EOF 会让 overlay 把最后一帧粘住
		args = append(args, "-loop", "1", "-i", s.path)
	}
	for _, a := range audios {
		args = append(args, "-i", a.path)
	}

	var fc strings.Builder
	for i, p := range panels {
		fmt.Fprintf(&fc, "[%d:v]scale=%d:%d:force_original_aspect_ratio=decrease,"+
			"pad=%d:%d:(ow-iw)/2:(oh-ih)/2:white,setsar=1,fps=%d,"+
			"fade=t=in:st=0:d=0.2,fade=t=out:st=%s:d=0.2[v%d];",
			i, req.Width, req.Height, req.Width, req.Height, req.FPS,
			ftoa(maxF(p.dur-0.2, 0)), i)
	}
	for i := range panels {
		fmt.Fprintf(&fc, "[v%d]", i)
	}
	fmt.Fprintf(&fc, "concat=n=%d:v=1:a=0[base];", len(panels))

	last := "base"
	for i, s := range subs {
		idx := len(panels) + i
		y := req.Height - render.DefaultStyle(req.Width).StripH - 40
		fmt.Fprintf(&fc, "[%s][%d:v]overlay=x=0:y=%d:enable='between(t,%s,%s)'[o%d];",
			last, idx, y, ftoa(s.start), ftoa(s.end), i)
		last = fmt.Sprintf("o%d", i)
	}

	hasAudio := len(audios) > 0
	if hasAudio {
		base := len(panels) + len(subs)
		for i, a := range audios {
			ms := int(a.start * 1000)
			fmt.Fprintf(&fc, "[%d:a]adelay=%d|%d[a%d];", base+i, ms, ms, i)
		}
		for i := range audios {
			fmt.Fprintf(&fc, "[a%d]", i)
		}
		if len(audios) > 1 {
			// normalize=0：句子少时不要把整体音量抬高
			// dropout_transition=0：某句讲完时不要出现音量跳变
			fmt.Fprintf(&fc, "amix=inputs=%d:normalize=0:dropout_transition=0[mix];", len(audios))
		} else {
			fc.WriteString("anull[mix];")
		}
		fc.WriteString("[mix]apad[aout]")
	} else {
		// 去掉末尾多余的分号
		s := fc.String()
		fc.Reset()
		fc.WriteString(strings.TrimSuffix(s, ";"))
	}

	args = append(args, "-filter_complex", fc.String(), "-map", "["+last+"]")
	if hasAudio {
		args = append(args, "-map", "[aout]", "-c:a", "aac", "-b:a", "192k")
	} else {
		args = append(args, "-an")
	}
	// 不能用 -shortest：混音轨常比画面短，会把成片截断（旧实现踩过）
	args = append(args, "-t", ftoa(total),
		"-c:v", f.Encoder, "-pix_fmt", "yuv420p", "-r", strconv.Itoa(req.FPS),
		"-movflags", "+faststart", out)

	cmd := exec.CommandContext(ctx, f.Bin, args...)
	configureProcGroup(cmd) // Windows 上需按进程组终止，否则 ffmpeg 会残留
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, model.Wrap(err, model.CodeFfmpegFailed, "无法启动 ffmpeg")
	}
	go parseProgress(stdout, total, onProgress)

	if err := cmd.Wait(); err != nil {
		if ctx.Err() != nil {
			_ = os.Remove(out)
			return nil, ctx.Err()
		}
		return nil, model.Wrap(err, model.CodeFfmpegFailed, "合成失败：%s",
			tail(stderr.String(), 400))
	}
	onProgress(1)
	// 首帧封面：播放前 <video> 只是一块黑，WKWebView 与 WebView2 在这点上还
	// 各不相同。抽一张真实首帧当 poster，比让平台各自决定要稳。
	// 抽帧失败不算合成失败——成片已经在了，封面只是锦上添花。
	poster := filepath.Join(req.Dir, "output", "poster.jpg")
	if err := f.extractPoster(ctx, out, poster); err != nil {
		poster = ""
	}
	return &Result{Path: out, PosterPath: poster, Engine: "ffmpeg"}, nil
}

// extractPoster 抽取成片的首帧。
//
// -ss 放在 -i 之前走的是快速定位，对首帧足够；-frames:v 1 只解一帧，
// 十几毫秒的事，不值得为它加进度回调。
func (f *FFmpeg) extractPoster(ctx context.Context, video, out string) error {
	cmd := exec.CommandContext(ctx, f.Bin,
		"-y", "-hide_banner", "-loglevel", "error",
		"-ss", "0", "-i", video, "-frames:v", "1", "-q:v", "3", out)
	if err := cmd.Run(); err != nil {
		return err
	}
	if fi, err := os.Stat(out); err != nil || fi.Size() == 0 {
		return model.Errf(model.CodeFfmpegFailed, "封面为空")
	}
	return nil
}

// parseProgress 解析 -progress 的 key=value 流。
// 比解析 stderr 的 time= 更稳：格式固定，不受 loglevel 影响。
func parseProgress(r io.Reader, total float64, onProgress Progress) {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := sc.Text()
		v, ok := strings.CutPrefix(line, "out_time_ms=")
		if !ok || total <= 0 {
			continue
		}
		us, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			continue
		}
		p := us / 1e6 / total
		if p > 1 {
			p = 1
		}
		if p >= 0 {
			onProgress(p)
		}
	}
}

func ftoa(f float64) string { return strconv.FormatFloat(f, 'f', 3, 64) }

func maxF(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func tail(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return "…" + s[len(s)-n:]
}
