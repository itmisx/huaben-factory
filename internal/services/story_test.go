package services

import (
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
