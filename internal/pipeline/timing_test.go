package pipeline

import (
	"math"
	"os"
	"strings"
	"testing"

	"huaben-factory/internal/model"
)

func p(v float64) *float64 { return &v }

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

// 黄金样本取自旧项目 whiteboard-video/backend/app/services/timing.py 的实际输出。
// 时间轴是移植风险最高的一处：算错不会崩，只会让字幕整体偏移，冒烟测不出来。
//
// **一处有意的偏离**：旧实现把片头留白也加在首格的 show_start_s 上，于是成片
// 开头 0.3 秒没有任何画面——实机抽帧确认为纯黑。留白是音频的事（开口前静一拍），
// 画面应当从 0 秒就在。故首格改为 start=0，并把这 0.3 秒吸收进自己的时长。
// 台词起点一律不动，与旧实现逐值一致。
func TestBuildTimeline_与旧实现逐值一致(t *testing.T) {
	sb := &model.Storyboard{Panels: []model.Panel{
		{PanelID: "p01", Lines: []model.Line{{DurationS: p(3.24)}, {DurationS: p(2.10)}}},
		{PanelID: "p02", Lines: []model.Line{{DurationS: p(2.36)}}},
		{PanelID: "p03", Lines: []model.Line{{DurationS: p(2.88)}, {DurationS: p(1.52)}, {DurationS: p(3.40)}}},
	}}
	total := BuildTimeline(sb)

	if !near(total, 16.85) {
		t.Errorf("总时长 = %v，旧实现为 16.85", total)
	}
	want := []struct {
		start, dur float64
		lines      []float64
	}{
		// 首格：旧实现为 {0.3, 5.69}，现改为从 0 开始并吸收那 0.3 秒
		{0, 5.99, []float64{0.3, 3.54}},
		{5.99, 2.71, []float64{5.99}},
		{8.7, 8.15, []float64{8.7, 11.58, 13.1}},
	}
	for i, w := range want {
		got := sb.Panels[i]
		if !near(*got.ShowStartS, w.start) {
			t.Errorf("p%02d show_start_s = %v，期望 %v", i+1, *got.ShowStartS, w.start)
		}
		if !near(*got.ShowDurationS, w.dur) {
			t.Errorf("p%02d show_duration_s = %v，期望 %v", i+1, *got.ShowDurationS, w.dur)
		}
		for j, ws := range w.lines {
			if !near(*got.Lines[j].StartS, ws) {
				t.Errorf("p%02d/%d start_s = %v，期望 %v", i+1, j, *got.Lines[j].StartS, ws)
			}
		}
	}
}

func TestBuildTimeline_首句紧跟片头留白(t *testing.T) {
	sb := &model.Storyboard{Panels: []model.Panel{
		{Lines: []model.Line{{DurationS: p(1.0)}}},
	}}
	BuildTimeline(sb)
	if !near(*sb.Panels[0].Lines[0].StartS, LeadS) {
		t.Errorf("首句应从 LeadS=%v 开始，实际 %v", LeadS, *sb.Panels[0].Lines[0].StartS)
	}
}

func TestBuildTimeline_格间无缝衔接(t *testing.T) {
	sb := &model.Storyboard{Panels: []model.Panel{
		{Lines: []model.Line{{DurationS: p(2.0)}}},
		{Lines: []model.Line{{DurationS: p(3.0)}}},
	}}
	BuildTimeline(sb)
	p1End := *sb.Panels[0].ShowStartS + *sb.Panels[0].ShowDurationS
	if !near(p1End, *sb.Panels[1].ShowStartS) {
		t.Errorf("下一格应紧接上一格结束点：p1 结束 %v，p2 开始 %v", p1End, *sb.Panels[1].ShowStartS)
	}
}

func TestSRT_格式与角色前缀(t *testing.T) {
	sb := &model.Storyboard{
		Characters: []model.Character{{ID: "sun", Name: "小太阳"}},
		Panels: []model.Panel{{Lines: []model.Line{
			{Speaker: model.SpeakerNarrator, Text: "旁白一句", DurationS: p(2.0)},
			{Speaker: "sun", Text: "角色一句", DurationS: p(1.5)},
		}}},
	}
	BuildTimeline(sb)
	dir := t.TempDir()
	if err := WriteSRT(dir, sb); err != nil {
		t.Fatal(err)
	}
	data := readFile(t, dir+"/subtitle.srt")

	if !strings.Contains(data, "00:00:00,300 --> 00:00:02,300") {
		t.Errorf("时间码格式不符：\n%s", data)
	}
	if strings.Contains(data, "：旁白一句") {
		t.Error("旁白不应带角色名前缀")
	}
	if !strings.Contains(data, "小太阳：角色一句") {
		t.Errorf("角色行应带名称前缀：\n%s", data)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// 画面必须从 0 秒就在，否则成片开头是一段黑场。
func TestBuildTimeline_首格无黑场(t *testing.T) {
	sb := &model.Storyboard{Panels: []model.Panel{
		{PanelID: "p01", Lines: []model.Line{{DurationS: p(2.0)}}},
		{PanelID: "p02", Lines: []model.Line{{DurationS: p(2.0)}}},
	}}
	BuildTimeline(sb)

	if !near(*sb.Panels[0].ShowStartS, 0) {
		t.Errorf("首格应从 0 秒开始，实际 %v——开头会是黑场", *sb.Panels[0].ShowStartS)
	}
	// 留白被吸收，而非凭空消失：首句仍在 LeadS 处开口
	if !near(*sb.Panels[0].Lines[0].StartS, LeadS) {
		t.Errorf("首句仍应在 LeadS=%v 开口，实际 %v", LeadS, *sb.Panels[0].Lines[0].StartS)
	}
	// 画面首尾相接，中间不留空档
	end := *sb.Panels[0].ShowStartS + *sb.Panels[0].ShowDurationS
	if !near(end, *sb.Panels[1].ShowStartS) {
		t.Errorf("首格结束于 %v，次格始于 %v，中间有空档", end, *sb.Panels[1].ShowStartS)
	}
}
