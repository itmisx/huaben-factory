package model

import "testing"

func newStory(states map[string]StageState) *Story {
	s := &Story{Stages: NewStages()}
	for k, v := range states {
		s.Stages[k] = v
	}
	return s
}

func TestStageReady_遵循真实依赖(t *testing.T) {
	cases := []struct {
		name   string
		states map[string]StageState
		want   map[string]bool
	}{
		{
			name:   "全新故事：只有编剧可跑",
			states: nil,
			want: map[string]bool{
				StageStoryboard: true, StageImage: false, StageAudio: false,
				StageTiming: false, StageCompose: false,
			},
		},
		{
			name:   "分镜就绪：画面与语音都可跑，时间轴不可",
			states: map[string]StageState{StageStoryboard: StageDone},
			want: map[string]bool{
				StageImage: true, StageAudio: true, StageTiming: false, StageCompose: false,
			},
		},
		{
			name: "只完成画面：时间轴仍需等语音",
			states: map[string]StageState{
				StageStoryboard: StageDone, StageImage: StageDone,
			},
			want: map[string]bool{StageTiming: false},
		},
		{
			name: "画面与语音齐备：时间轴可跑，合成不可",
			states: map[string]StageState{
				StageStoryboard: StageDone, StageImage: StageDone, StageAudio: StageDone,
			},
			want: map[string]bool{StageTiming: true, StageCompose: false},
		},
		{
			name: "缓存命中的 skipped 同样算已产出",
			states: map[string]StageState{
				StageStoryboard: StageDone, StageImage: StageSkipped, StageAudio: StageSkipped,
			},
			want: map[string]bool{StageTiming: true},
		},
		{
			name: "失败不算已产出：下游不可达",
			states: map[string]StageState{
				StageStoryboard: StageDone, StageImage: StageFailed, StageAudio: StageDone,
			},
			want: map[string]bool{StageTiming: false},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newStory(c.states)
			for stage, want := range c.want {
				if got := s.StageReady(stage); got != want {
					t.Errorf("StageReady(%s) = %v, 期望 %v", stage, got, want)
				}
			}
		})
	}
}

func TestMaxReadyStage(t *testing.T) {
	cases := []struct {
		states map[string]StageState
		want   int
	}{
		{nil, 1},
		{map[string]StageState{StageStoryboard: StageDone}, 3},
		{map[string]StageState{StageStoryboard: StageDone, StageImage: StageDone, StageAudio: StageDone}, 4},
		{map[string]StageState{
			StageStoryboard: StageDone, StageImage: StageDone,
			StageAudio: StageDone, StageTiming: StageDone,
		}, 5},
	}
	for _, c := range cases {
		if got := newStory(c.states).MaxReadyStage(); got != c.want {
			t.Errorf("states=%v MaxReadyStage=%d, 期望 %d", c.states, got, c.want)
		}
	}
}

func TestInvalidateFrom_只影响下游(t *testing.T) {
	s := newStory(map[string]StageState{
		StageStoryboard: StageDone, StageImage: StageDone, StageAudio: StageDone,
		StageTiming: StageDone, StageCompose: StageDone,
	})
	changed := s.InvalidateFrom(StageImage)
	if len(changed) != 4 {
		t.Fatalf("期望失效 4 个阶段，实际 %v", changed)
	}
	if s.Stage(StageStoryboard) != StageDone {
		t.Error("上游 storyboard 不应被影响")
	}
	for _, st := range []string{StageImage, StageAudio, StageTiming, StageCompose} {
		if s.Stage(st) != StagePending {
			t.Errorf("%s 应被置为 pending，实际 %s", st, s.Stage(st))
		}
	}
}

func TestFirstIncomplete(t *testing.T) {
	s := newStory(map[string]StageState{StageStoryboard: StageDone, StageImage: StageSkipped})
	if got := s.FirstIncomplete(); got != StageAudio {
		t.Errorf("FirstIncomplete = %s, 期望 %s", got, StageAudio)
	}
	all := newStory(map[string]StageState{
		StageStoryboard: StageDone, StageImage: StageDone, StageAudio: StageDone,
		StageTiming: StageDone, StageCompose: StageDone,
	})
	if got := all.FirstIncomplete(); got != "" {
		t.Errorf("全部完成时应返回空串，实际 %q", got)
	}
}

// 下游作废必须按依赖推导，不能简单地取 StageOrder 里靠后的那些。
// image 与 audio 是并列的兄弟，都只依赖 storyboard——重跑出图不该作废配音。
func TestDependents_按依赖而非顺序(t *testing.T) {
	cases := map[string][]string{
		StageStoryboard: {StageImage, StageAudio, StageTiming, StageCompose},
		StageImage:      {StageTiming, StageCompose},
		StageAudio:      {StageTiming, StageCompose},
		StageTiming:     {StageCompose},
		StageCompose:    nil,
	}
	for stage, want := range cases {
		got := Dependents(stage)
		if len(got) != len(want) {
			t.Errorf("%s 的下游 = %v，期望 %v", stage, got, want)
			continue
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("%s 的下游 = %v，期望 %v", stage, got, want)
				break
			}
		}
	}
}

// 重跑一步之后，它的下游产物就过期了，必须重置；兄弟阶段不受牵连。
func TestInvalidateDependents_只动真正的下游(t *testing.T) {
	st := &Story{Stages: NewStages()}
	for _, n := range StageOrder {
		st.Stages[n] = StageDone
	}
	changed := st.InvalidateDependents(StageImage)

	if st.Stages[StageAudio] != StageDone {
		t.Error("配音与出图并列，不该被出图的重跑作废")
	}
	if st.Stages[StageStoryboard] != StageDone {
		t.Error("上游不该被下游的重跑作废")
	}
	for _, n := range []string{StageTiming, StageCompose} {
		if st.Stages[n] != StagePending {
			t.Errorf("%s 是出图的下游，应被重置", n)
		}
	}
	if len(changed) != 2 {
		t.Errorf("应报告 2 个被作废的阶段，实得 %v", changed)
	}
}
