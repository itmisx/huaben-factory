// Package pipeline 是领域服务层（M2–M6）。
// 它不 import Wails，可脱离 GUI 单测，也便于日后加 CLI。
package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"huaben-factory/internal/model"
	"huaben-factory/internal/proc"
)

// 时间轴常量。**逐行移植自旧项目 whiteboard-video 的 services/timing.py，不得改动**——
// 改了会导致字幕与音频整体偏移，而这类偏差在冒烟里不易察觉。
const (
	LeadS = 0.3  // 片头留白
	GapS  = 0.35 // 格间缓冲
)

// BuildTimeline 填充各 line 的 start_s 与各 panel 的 show_start_s / show_duration_s，
// 返回成片总时长。
//
// 语义：全局片头 LeadS 起步；句时长串行累加；每格尾部追加 GapS 缓冲，
// 下一格紧接上一格结束点。
func BuildTimeline(sb *model.Storyboard) float64 {
	if sb == nil {
		return 0
	}
	cursor := LeadS
	for i := range sb.Panels {
		p := &sb.Panels[i]
		start := cursor
		// 片头留白是**音频**的事——开口前先静一拍。画面必须从 0 秒就在，
		// 否则成片开头是一段黑场（旧项目即如此，此处是有意的偏离）。
		// 首格因此从 0 开始，把这段留白吸收进自己的时长里。
		if i == 0 {
			start = 0
		}
		p.ShowStartS = &start
		for j := range p.Lines {
			s := cursor
			p.Lines[j].StartS = &s
			cursor += durOr(p.Lines[j].DurationS, 1.0)
		}
		d := cursor - start + GapS
		p.ShowDurationS = &d
		cursor += GapS
	}
	return cursor
}

func durOr(v *float64, d float64) float64 {
	if v == nil {
		return d
	}
	return *v
}

// SpeakerLabel 是字幕中角色名的前缀；旁白无前缀。
func SpeakerLabel(sb *model.Storyboard, speaker string) string {
	if c := sb.Character(speaker); c != nil {
		return c.Name + "："
	}
	return ""
}

// WriteSRT 导出可被剪映 / PR 导入的字幕。
func WriteSRT(dir string, sb *model.Storyboard) error {
	var b strings.Builder
	idx := 1
	for _, p := range sb.Panels {
		for _, l := range p.Lines {
			if l.StartS == nil || l.DurationS == nil {
				continue
			}
			startMs := int(*l.StartS * 1000)
			endMs := int((*l.StartS + *l.DurationS) * 1000)
			fmt.Fprintf(&b, "%d\n%s --%s %s\n%s%s\n\n",
				idx, srtTime(startMs), ">", srtTime(endMs),
				SpeakerLabel(sb, l.Speaker), l.Text)
			idx++
		}
	}
	return os.WriteFile(filepath.Join(dir, "subtitle.srt"), []byte(b.String()), 0o644)
}

func srtTime(ms int) string {
	h, ms := ms/3600000, ms%3600000
	m, ms := ms/60000, ms%60000
	s, ms := ms/1000, ms%1000
	return fmt.Sprintf("%02d:%02d:%02d,%03d", h, m, s, ms)
}

// Caption 是 captions.json 的条目，保留旧项目的格式以便外部工具复用。
type Caption struct {
	Text        string   `json:"text"`
	StartMs     int      `json:"startMs"`
	EndMs       int      `json:"endMs"`
	TimestampMs *int     `json:"timestampMs"`
	Confidence  *float64 `json:"confidence"`
}

func WriteCaptions(dir string, sb *model.Storyboard) error {
	caps := []Caption{}
	for _, p := range sb.Panels {
		for _, l := range p.Lines {
			if l.StartS == nil || l.DurationS == nil {
				continue
			}
			caps = append(caps, Caption{
				Text:    SpeakerLabel(sb, l.Speaker) + l.Text,
				StartMs: int(*l.StartS * 1000),
				EndMs:   int((*l.StartS + *l.DurationS) * 1000),
			})
		}
	}
	data, err := json.MarshalIndent(caps, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "captions.json"), data, 0o644)
}

// ProbeDuration 用 ffprobe 读音频的**实际**时长。
// 不用估算：字幕与音频的偏差要求 ≤200ms，估算撑不住这个精度。
func ProbeDuration(ctx context.Context, ffprobe, path string) (float64, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ffprobe,
		"-v", "error", "-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1", path)
	proc.Hide(cmd)
	out, err := cmd.Output()
	if err != nil {
		return 0, model.Wrap(err, model.CodeFfmpegFailed, "ffprobe 读取时长失败")
	}
	return strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
}
