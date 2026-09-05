package services

import (
	"strings"
	"testing"

	"huaben-factory/internal/config"
	"huaben-factory/internal/model"
	"huaben-factory/internal/orchestr"
	"huaben-factory/internal/store"
)

// newTestDeps 组一套用隔离根目录的依赖，不碰真实数据与真实钥匙串。
func newTestDeps(t *testing.T) *Deps {
	t.Helper()
	paths := store.NewPathsAt(t.TempDir())
	cfg := config.New(paths)
	if err := cfg.Load(); err != nil {
		t.Fatal(err)
	}
	st := store.New(paths)
	if err := st.Load(); err != nil {
		t.Fatal(err)
	}
	bus := orchestr.NewBus()
	runner := orchestr.NewRunner(st, bus, orchestr.Providers{}, orchestr.NewGates(1, 1))
	return NewDeps(st, bus, runner, cfg)
}

// 目标时长此前只有前端 input 的 min/max，后端一行不查。
// 一个过大的时长不会在提交时报错，而是在编剧那步反复超时后才失败——
// 用户看到的是「超时」，看不出真实原因是「这个时长根本做不出来」。
func TestValidDuration(t *testing.T) {
	cases := []struct {
		d  int
		ok bool
	}{
		{0, true},   // 0 表示沿用默认，不算错
		{15, true},  // 下界
		{60, true},  // 常用
		{180, true}, // 上界
		{14, false},
		{181, false},
		{600, false}, // 曾经界面允许，实际必然失败
		{-1, false},
	}
	for _, c := range cases {
		err := validDuration(c.d)
		if c.ok && err != nil {
			t.Errorf("%d 秒应被接受，实得：%v", c.d, err)
		}
		if !c.ok {
			if err == nil {
				t.Errorf("%d 秒应被拒绝", c.d)
			} else if model.CodeOf(err) != model.CodeInvalidInput {
				t.Errorf("%d 秒的错误码 = %s，期望 %s", c.d, model.CodeOf(err), model.CodeInvalidInput)
			}
		}
	}
}

// 新建故事时未指定的参数必须取设置页「基础」组的默认值。
// 这条串起「配置 → 服务层 → 落盘」，是这个功能真正的契约——
// 只测 StoryDefaults() 读得对没用，得确认它真的进了故事。
func TestCreate_未指定参数取配置默认值(t *testing.T) {
	d := newTestDeps(t)
	if err := d.Cfg.Set(map[string]string{
		config.KeyDefaultAspect:    model.AspectPortrait,
		config.KeyDefaultStyle:     model.StyleMono,
		config.KeyDefaultDurationS: "45",
	}); err != nil {
		t.Fatal(err)
	}
	svc := NewStoryService(d)
	p, err := NewProjectService(d).Create(CreateProjectIn{Name: "剧集"})
	if err != nil {
		t.Fatal(err)
	}

	// 只给必填项，画幅/画风/时长一概不传
	v, err := svc.Create(p.ProjectID, CreateStoryIn{Title: "第一话", Topic: "命题"})
	if err != nil {
		t.Fatal(err)
	}
	st, err := d.Store.LoadStory(p.ProjectID, v.StoryID)
	if err != nil {
		t.Fatal(err)
	}
	sb := st.Storyboard
	if sb.AspectRatio != model.AspectPortrait {
		t.Errorf("画幅 = %q，期望配置里的 %q", sb.AspectRatio, model.AspectPortrait)
	}
	if sb.Style != model.StyleMono {
		t.Errorf("画风 = %q，期望配置里的 %q", sb.Style, model.StyleMono)
	}
	if sb.DurationTargetS != 45 {
		t.Errorf("时长 = %d，期望配置里的 45", sb.DurationTargetS)
	}

	// 显式指定时以入参为准，配置不该覆盖用户当次的选择
	v2, err := svc.Create(p.ProjectID, CreateStoryIn{
		Title: "第二话", Topic: "命题", AspectRatio: model.AspectLandscape, DurationS: 30})
	if err != nil {
		t.Fatal(err)
	}
	st2, _ := d.Store.LoadStory(p.ProjectID, v2.StoryID)
	if st2.Storyboard.AspectRatio != model.AspectLandscape || st2.Storyboard.DurationTargetS != 30 {
		t.Errorf("显式入参被配置覆盖了：%+v", st2.Storyboard)
	}
}

// 每个字段作废到哪一步，是一张必须显式钉住的表。
//
// 画风原先只作废「分镜画面」，而风格锚点是生成故事板时就烤进 visual_prompt_en
// 的，出图直接用存下来的那一串——只重出图用的还是旧锚点，改了画风什么也没发生，
// 界面却报告已重跑。「成功了但没生效」是最难查的一类，所以这张表要有测试。
func TestUpdate_各字段作废到正确的阶段(t *testing.T) {
	cases := []struct {
		name string
		edit func(*UpdateStoryIn)
		want []string // 期望被作废的阶段，按 StageOrder
	}{
		{"只改标题不作废任何阶段", func(in *UpdateStoryIn) { in.Title = "新标题" }, nil},
		{"改故事简述要重编剧本", func(in *UpdateStoryIn) { in.Topic = "换个命题" },
			[]string{"storyboard", "image", "audio", "timing", "compose"}},
		{"改目标时长要重编剧本", func(in *UpdateStoryIn) { in.DurationS = 90 },
			[]string{"storyboard", "image", "audio", "timing", "compose"}},
		{"改画幅只需重出图", func(in *UpdateStoryIn) { in.AspectRatio = model.AspectPortrait },
			[]string{"image", "audio", "timing", "compose"}},
		{"改画风要重编剧本", func(in *UpdateStoryIn) { in.Style = model.StyleMono },
			[]string{"storyboard", "image", "audio", "timing", "compose"}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			deps := newTestDeps(t)
			svc := NewStoryService(deps)
			if _, err := deps.Store.CreateProject("p1", "科普", "", ""); err != nil {
				t.Fatal(err)
			}
			st, err := deps.Store.CreateStory("p1", "s1", "标题", "命题", "")
			if err != nil {
				t.Fatal(err)
			}
			// 摆成「全部跑完」，否则 InvalidateFrom 只回报状态真的变了的阶段
			st.Storyboard = &model.Storyboard{
				Version: 1, DurationTargetS: 60,
				AspectRatio: model.AspectLandscape, Style: model.StyleFull,
			}
			for _, n := range model.StageOrder {
				st.Stages[n] = model.StageDone
			}
			if err := deps.Store.SaveStory(st); err != nil {
				t.Fatal(err)
			}

			in := UpdateStoryIn{
				Title: "标题", Topic: "命题", DurationS: 60,
				AspectRatio: model.AspectLandscape, Style: model.StyleFull,
			}
			c.edit(&in)

			_, got, err := svc.Update("p1", "s1", in)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Join(got, ",") != strings.Join(c.want, ",") {
				t.Errorf("作废阶段 = %v，期望 %v", got, c.want)
			}
		})
	}
}
