package orchestr

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"huaben-factory/internal/ffbin"
	"huaben-factory/internal/model"
	composerfake "huaben-factory/internal/provider/composer"
	imagefake "huaben-factory/internal/provider/image"
	textfake "huaben-factory/internal/provider/text"
	ttsfake "huaben-factory/internal/provider/tts"
	"huaben-factory/internal/store"
)

// recorder 收集事件，用于断言编排过程而非只看最终产物。
type recorder struct {
	mu     chan struct{}
	topics []string
	kinds  map[string]int
	// 留原始事件，便于断言载荷而不只是计数——「事件发了但字段是空的」
	// 这类问题，只统计次数是测不出来的
	panelEvs   []PanelEvent
	stageEvs   []StageEvent
	lineEvs    []LineEvent
	composeEvs []ComposeEvent
}

func newRecorder() *recorder {
	return &recorder{mu: make(chan struct{}, 1), kinds: map[string]int{}}
}

func (r *recorder) Emit(topic string, data any) {
	r.mu <- struct{}{}
	defer func() { <-r.mu }()
	r.topics = append(r.topics, topic)
	switch v := data.(type) {
	case StageEvent:
		r.kinds["stage:"+v.Stage+":"+string(v.State)]++
		r.stageEvs = append(r.stageEvs, v)
	case PanelEvent:
		r.kinds["panel:"+v.State]++
		r.panelEvs = append(r.panelEvs, v)
	case LineEvent:
		r.kinds["line:"+v.State]++
		r.lineEvs = append(r.lineEvs, v)
	case ComposeEvent:
		r.kinds["compose:"+v.State]++
		r.composeEvs = append(r.composeEvs, v)
	case StoryStatusEvent:
		r.kinds["status:"+string(v.Status)]++
	}
}

func (r *recorder) stages() []StageEvent {
	r.mu <- struct{}{}
	defer func() { <-r.mu }()
	return append([]StageEvent(nil), r.stageEvs...)
}

func (r *recorder) panels() []PanelEvent {
	r.mu <- struct{}{}
	defer func() { <-r.mu }()
	return append([]PanelEvent(nil), r.panelEvs...)
}

func (r *recorder) lines() []LineEvent {
	r.mu <- struct{}{}
	defer func() { <-r.mu }()
	return append([]LineEvent(nil), r.lineEvs...)
}

func (r *recorder) composes() []ComposeEvent {
	r.mu <- struct{}{}
	defer func() { <-r.mu }()
	return append([]ComposeEvent(nil), r.composeEvs...)
}

func setup(t *testing.T) (*store.Store, *Runner, *recorder) {
	t.Helper()
	st := store.New(store.NewPathsAt(t.TempDir()))
	if err := st.Load(); err != nil {
		t.Fatal(err)
	}
	rec := newRecorder()
	bus := NewBus()
	bus.SetEmitter(rec)

	// ffprobe 可用时走实测路径，不可用则退回 Provider 的参考时长
	ff := ffbin.Detect(context.Background(), "")
	prov := Providers{
		Text: textfake.NewFake(), Image: imagefake.NewFake(), TTS: ttsfake.NewFake(),
		Composer: composerfake.NewFake(), // 冒烟不依赖 ffmpeg；真实合成由 compose_test 覆盖
	}
	if ff.Found {
		prov.FfprobePath = ff.FfprobePath
	}
	return st, NewRunner(st, bus, prov, NewGates(2, 2)), rec
}

func waitIdle(t *testing.T, r *Runner, storyID string) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if !r.IsRunning(storyID) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("等待运行结束超时")
}

// 不联网、不计费的全链路：命题 → 分镜 → 出图 → 配音 → 时间轴 → 合成。
func TestRun_全链路冒烟(t *testing.T) {
	st, runner, rec := setup(t)
	p, err := st.CreateProject("p1", "科普系列", "", "")
	if err != nil {
		t.Fatal(err)
	}
	story, err := st.CreateStory("p1", "s1", "光合作用是什么", "用白板漫画讲光合作用", "")
	if err != nil {
		t.Fatal(err)
	}
	story.Storyboard = &model.Storyboard{Version: 1, DurationTargetS: 18,
		AspectRatio: model.AspectLandscape, Style: model.StyleMono}
	if err := st.SaveStory(story); err != nil {
		t.Fatal(err)
	}

	if err := runner.Run("p1", "s1", RunRequest{}); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, runner, "s1")

	got, err := st.LoadStory("p1", "s1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != model.StatusDone {
		t.Fatalf("状态 = %s，期望 done；error=%s", got.Status, got.Error)
	}
	for _, stage := range model.StageOrder {
		if !got.Stage(stage).Settled() {
			t.Errorf("阶段 %s = %s，期望已产出", stage, got.Stage(stage))
		}
	}

	dir := store.StoryDir(p.WorkDir, "s1")
	// 产物必须是真实文件：空文件会让冒烟"跑通"却掩盖真实链路的问题
	for i := range got.Storyboard.Panels {
		pn := got.Storyboard.Panels[i]
		if pn.ImageFile == "" {
			t.Fatalf("%s 未回填 image_file", pn.PanelID)
		}
		fi, err := os.Stat(filepath.Join(dir, pn.ImageFile))
		if err != nil || fi.Size() < 100 {
			t.Errorf("%s 的图片不是有效文件：%v", pn.PanelID, err)
		}
		if pn.Seed == nil || *pn.Seed == 0 {
			t.Errorf("%s 未回写 seed，无法复现", pn.PanelID)
		}
		for j, ln := range pn.Lines {
			if ln.AudioFile == "" || ln.DurationS == nil || *ln.DurationS <= 0 {
				t.Errorf("%s/%d 音频或时长缺失", pn.PanelID, j)
			}
			if ln.StartS == nil {
				t.Errorf("%s/%d 未填时间轴起点", pn.PanelID, j)
			}
		}
	}
	for _, f := range []string{"subtitle.srt", "captions.json"} {
		if !store.Exists(filepath.Join(dir, f)) {
			t.Errorf("缺少产物 %s", f)
		}
	}

	// 事件：五个阶段各有 done，逐格逐句事件齐全
	for _, stage := range model.StageOrder {
		if rec.kinds["stage:"+stage+":done"] == 0 {
			t.Errorf("缺少 %s 阶段的 done 事件", stage)
		}
	}
	if rec.kinds["panel:done"] != len(got.Storyboard.Panels) {
		t.Errorf("panel:done 事件数 = %d，期望 %d", rec.kinds["panel:done"], len(got.Storyboard.Panels))
	}
	if rec.kinds["status:done"] == 0 {
		t.Error("缺少终态的全局状态广播")
	}
	// 全局主题必须被用到，否则侧栏无法反映未打开故事的状态
	hasGlobal := false
	for _, tp := range rec.topics {
		if tp == TopicStoryStatus {
			hasGlobal = true
		}
	}
	if !hasGlobal {
		t.Error("未向 app:story-status 广播")
	}
}

func TestRun_同一故事不允许并发(t *testing.T) {
	st, runner, _ := setup(t)
	st.CreateProject("p1", "科普", "", "")
	story, _ := st.CreateStory("p1", "s1", "标题", "命题", "")
	story.Storyboard = &model.Storyboard{Version: 1, DurationTargetS: 60}
	st.SaveStory(story)

	if err := runner.Run("p1", "s1", RunRequest{}); err != nil {
		t.Fatal(err)
	}
	err := runner.Run("p1", "s1", RunRequest{})
	if err == nil {
		t.Fatal("第二次 Run 应被拒绝")
	}
	if ae, ok := err.(*model.AppError); !ok || ae.Code != model.CodeConflict {
		t.Errorf("期望 CONFLICT，实际 %v", err)
	}
	waitIdle(t, runner, "s1")
}

func TestRun_取消不产生失败态(t *testing.T) {
	st, runner, _ := setup(t)
	st.CreateProject("p1", "科普", "", "")
	story, _ := st.CreateStory("p1", "s1", "标题", "命题", "")
	story.Storyboard = &model.Storyboard{Version: 1, DurationTargetS: 120}
	st.SaveStory(story)

	runner.Run("p1", "s1", RunRequest{})
	time.Sleep(20 * time.Millisecond)
	_ = runner.Cancel("s1")
	waitIdle(t, runner, "s1")

	got, _ := st.LoadStory("p1", "s1")
	// 取消是用户意图，不该留下 failed
	for _, stage := range model.StageOrder {
		if got.Stage(stage) == model.StageFailed {
			t.Errorf("取消后阶段 %s 不应为 failed", stage)
		}
	}
	if got.Running() {
		t.Error("取消后不应仍有 running 阶段")
	}
}

func TestRun_单格重跑只动该格(t *testing.T) {
	st, runner, _ := setup(t)
	p, _ := st.CreateProject("p1", "科普", "", "")
	story, _ := st.CreateStory("p1", "s1", "标题", "命题", "")
	story.Storyboard = &model.Storyboard{Version: 1, DurationTargetS: 18}
	st.SaveStory(story)
	runner.Run("p1", "s1", RunRequest{})
	waitIdle(t, runner, "s1")

	dir := store.StoryDir(p.WorkDir, "s1")
	before, _ := st.LoadStory("p1", "s1")
	target := before.Storyboard.Panels[1].PanelID
	otherPath := filepath.Join(dir, before.Storyboard.Panels[0].ImageFile)
	otherInfo, _ := os.Stat(otherPath)

	time.Sleep(1100 * time.Millisecond) // 让 mtime 可区分
	if err := runner.Run("p1", "s1", RunRequest{
		Stages: []string{model.StageImage}, Panels: []string{target}, Force: true,
	}); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, runner, "s1")

	afterOther, _ := os.Stat(otherPath)
	if !afterOther.ModTime().Equal(otherInfo.ModTime()) {
		t.Error("单格重跑不应改动其它格的产物")
	}
	if !strings.Contains(target, "p") {
		t.Fatal("目标格标识异常")
	}
}

// extTTS 模拟真实 Provider 的行为：按自己的输出格式改写扩展名。
// openspeech 出的是 mp3，而编排层请求的是 .wav。
type extTTS struct{ ext string }

func (e extTTS) ID() string { return "ext" }
func (e extTTS) ListVoices(context.Context) ([]ttsfake.Voice, error) {
	return nil, nil
}
func (e extTTS) Synthesize(_ context.Context, req ttsfake.Request) (*ttsfake.Result, error) {
	out := strings.TrimSuffix(req.OutPath, filepath.Ext(req.OutPath)) + e.ext
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(out, []byte("not really audio"), 0o644); err != nil {
		return nil, err
	}
	return &ttsfake.Result{Path: out, DurationS: 1.5, Engine: "ext"}, nil
}

// 编排层必须记录 Provider 实际写出的路径，而不是自己拼的请求路径。
//
// 曾经记的是请求路径：openspeech 写出 .mp3，故事里却记成 .wav，于是
// ffprobe 量到的是不存在或上一次遗留的文件（时长 0 或诡异的旧值），
// 合成阶段也会混错音轨——整条链路“成功”了，产物却是错的。
func TestRunAudio_记录实际产物路径(t *testing.T) {
	st, runner, _ := setup(t)
	prov := *runner.providers()
	prov.TTS = extTTS{ext: ".mp3"}
	runner.SetProviders(prov)

	if _, err := st.CreateProject("p1", "科普系列", "", ""); err != nil {
		t.Fatal(err)
	}
	story, err := st.CreateStory("p1", "s1", "光合作用是什么", "用白板漫画讲光合作用", "")
	if err != nil {
		t.Fatal(err)
	}
	story.Storyboard = &model.Storyboard{Version: 1, DurationTargetS: 18,
		AspectRatio: model.AspectLandscape, Style: model.StyleMono}
	if err := st.SaveStory(story); err != nil {
		t.Fatal(err)
	}
	// 跑全链路：audio 的前置是 storyboard，单点 audio 会因前置未完成而不执行
	if err := runner.Run("p1", "s1", RunRequest{}); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, runner, "s1")

	got, err := st.LoadStory("p1", "s1")
	if err != nil {
		t.Fatal(err)
	}
	var checked int
	for _, pn := range got.Storyboard.Panels {
		for _, ln := range pn.Lines {
			if ln.AudioFile == "" {
				continue
			}
			checked++
			if filepath.Ext(ln.AudioFile) != ".mp3" {
				t.Errorf("记录的是请求路径而非实际产物：%s", ln.AudioFile)
			}
		}
	}
	if checked == 0 {
		t.Fatal("没有任何台词产出音频，用例未覆盖到目标路径")
	}
}

// 出图完成事件必须带上图片路径。
//
// 故事板要到整个阶段收尾才落盘并回传前端，事件不带路径的话，已经画完的格子
// 得等全部画完才一起显示——用户看到的是「卡住不动，然后一次性全出来」。
func TestRunImage_完成事件带图片路径(t *testing.T) {
	st, runner, rec := setup(t)
	if _, err := st.CreateProject("p1", "科普系列", "", ""); err != nil {
		t.Fatal(err)
	}
	story, err := st.CreateStory("p1", "s1", "光合作用是什么", "用白板漫画讲光合作用", "")
	if err != nil {
		t.Fatal(err)
	}
	story.Storyboard = &model.Storyboard{Version: 1, DurationTargetS: 18,
		AspectRatio: model.AspectLandscape, Style: model.StyleMono}
	if err := st.SaveStory(story); err != nil {
		t.Fatal(err)
	}
	if err := runner.Run("p1", "s1", RunRequest{}); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, runner, "s1")

	var done, withURL int
	for _, ev := range rec.panels() {
		if ev.State != "done" {
			continue
		}
		done++
		if ev.ImageURL != "" {
			withURL++
		}
	}
	if done == 0 {
		t.Fatal("没有任何完成事件，用例未覆盖到目标路径")
	}
	if withURL != done {
		t.Errorf("%d 个完成事件中只有 %d 个带了图片路径", done, withURL)
	}
}

// 事件里声明了产物路径的字段，就必须真的填上。
//
// 这类缺陷比字段不存在更隐蔽：类型检查过得去、编译没问题，只有运行时表现
// 异常——已完成的项要等整步跑完才显示。出图先中招，排查后发现配音与合成
// 是同一处漏填，故一并用一条用例守住。
func TestRun_产物事件必须带路径(t *testing.T) {
	st, runner, rec := setup(t)
	if _, err := st.CreateProject("p1", "科普系列", "", ""); err != nil {
		t.Fatal(err)
	}
	story, err := st.CreateStory("p1", "s1", "光合作用是什么", "用白板漫画讲光合作用", "")
	if err != nil {
		t.Fatal(err)
	}
	story.Storyboard = &model.Storyboard{Version: 1, DurationTargetS: 18,
		AspectRatio: model.AspectLandscape, Style: model.StyleMono}
	if err := st.SaveStory(story); err != nil {
		t.Fatal(err)
	}
	if err := runner.Run("p1", "s1", RunRequest{}); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, runner, "s1")

	checks := []struct {
		name  string
		total int
		with  int
	}{}

	var pDone, pURL int
	for _, ev := range rec.panels() {
		if ev.State == "done" {
			pDone++
			if ev.ImageURL != "" {
				pURL++
			}
		}
	}
	checks = append(checks, struct {
		name  string
		total int
		with  int
	}{"出图 ImageURL", pDone, pURL})

	var lDone, lURL int
	for _, ev := range rec.lines() {
		if ev.State == "done" {
			lDone++
			if ev.AudioURL != "" {
				lURL++
			}
		}
	}
	checks = append(checks, struct {
		name  string
		total int
		with  int
	}{"配音 AudioURL", lDone, lURL})

	var cDone, cURL int
	for _, ev := range rec.composes() {
		if ev.State == "done" {
			cDone++
			if ev.VideoURL != "" {
				cURL++
			}
		}
	}
	checks = append(checks, struct {
		name  string
		total int
		with  int
	}{"合成 VideoURL", cDone, cURL})

	for _, c := range checks {
		if c.total == 0 {
			t.Errorf("%s：没有任何完成事件，用例未覆盖到", c.name)
			continue
		}
		if c.with != c.total {
			t.Errorf("%s：%d 个完成事件中只有 %d 个带了路径", c.name, c.total, c.with)
		}
	}
}

// 已成片的故事必须能重新生成。
//
// 运行器会跳过已产出的阶段，因此不加 force 的整条运行在这种故事上什么都不做——
// 界面却照旧弹「已开始运行」，是个假回执。force 才是「已产出的也重做」。
func TestRun_已完成的故事需Force才会重跑(t *testing.T) {
	st, runner, rec := setup(t)
	if _, err := st.CreateProject("p1", "科普系列", "", ""); err != nil {
		t.Fatal(err)
	}
	story, err := st.CreateStory("p1", "s1", "光合作用是什么", "用白板漫画讲光合作用", "")
	if err != nil {
		t.Fatal(err)
	}
	story.Storyboard = &model.Storyboard{Version: 1, DurationTargetS: 18,
		AspectRatio: model.AspectLandscape, Style: model.StyleMono}
	if err := st.SaveStory(story); err != nil {
		t.Fatal(err)
	}
	// 先正常跑完一遍
	if err := runner.Run("p1", "s1", RunRequest{}); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, runner, "s1")

	countStoryboardRuns := func() int {
		n := 0
		for _, ev := range rec.stages() {
			if ev.Stage == model.StageStoryboard && ev.State == model.StageRunning {
				n++
			}
		}
		return n
	}
	first := countStoryboardRuns()
	if first == 0 {
		t.Fatal("首轮没跑起来，用例未覆盖到")
	}

	// 不加 force：应当原地不动
	if err := runner.Run("p1", "s1", RunRequest{}); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, runner, "s1")
	if got := countStoryboardRuns(); got != first {
		t.Errorf("不加 force 不该重跑，剧本分镜启动了 %d 次（首轮 %d 次）", got, first)
	}

	// 加 force：应当重跑
	if err := runner.Run("p1", "s1", RunRequest{Force: true}); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, runner, "s1")
	if got := countStoryboardRuns(); got <= first {
		t.Errorf("force 应当重跑，剧本分镜仍只启动了 %d 次", got)
	}
}

// seedSpy 记下每次出图实际收到的 seed。
type seedSpy struct {
	mu    sync.Mutex
	seeds []int64
}

func (s *seedSpy) ID() string { return "seedspy" }

func (s *seedSpy) GeneratePanel(_ context.Context, req imagefake.Request) (*imagefake.Result, error) {
	s.mu.Lock()
	s.seeds = append(s.seeds, req.Seed)
	s.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(req.OutPath), 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(req.OutPath, []byte("png"), 0o644); err != nil {
		return nil, err
	}
	// 模拟真实后端：没给 seed 就自己取一个，并如实回传
	seed := req.Seed
	if seed == 0 {
		seed = 20260906
	}
	return &imagefake.Result{Path: req.OutPath, SeedUsed: seed, Backend: "seedspy"}, nil
}

// 重绘必须换一张图，所以不能把上次存下的 seed 钉回请求里。
//
// 曾经会：首次出图把 SeedUsed 写进 panel.Seed，重绘时又原样读回来当入参。
// 后端若认这个参数，同 prompt + 同 seed 得到的就是同一张图——用户点了「重绘」，
// 画面纹丝不动，而界面一路显示成功，看不出是哪一步把它锁死的。
func TestRunImage_重绘不复用上次的种子(t *testing.T) {
	st, runner, _ := setup(t)
	spy := &seedSpy{}
	prov := *runner.providers()
	prov.Image = spy
	runner.SetProviders(prov)

	if _, err := st.CreateProject("p1", "科普", "", ""); err != nil {
		t.Fatal(err)
	}
	story, err := st.CreateStory("p1", "s1", "标题", "命题", "")
	if err != nil {
		t.Fatal(err)
	}
	story.Storyboard = &model.Storyboard{Version: 1, DurationTargetS: 18}
	if err := st.SaveStory(story); err != nil {
		t.Fatal(err)
	}

	// 先走完整链路：分镜阶段才会产出格子，只跑 image 的话没有东西可画
	runner.Run("p1", "s1", RunRequest{})
	waitIdle(t, runner, "s1")

	after, _ := st.LoadStory("p1", "s1")
	if after.Storyboard == nil || len(after.Storyboard.Panels) == 0 {
		t.Fatal("首轮没有产出分镜")
	}
	target := after.Storyboard.Panels[0]
	if target.Seed == nil || *target.Seed == 0 {
		t.Fatalf("出图后应留下 seed 存档，实际 %v", target.Seed)
	}

	spy.mu.Lock()
	spy.seeds = nil
	spy.mu.Unlock()

	if err := runner.Run("p1", "s1", RunRequest{
		Stages: []string{model.StageImage}, Panels: []string{target.PanelID}, Force: true,
	}); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, runner, "s1")

	spy.mu.Lock()
	got := append([]int64(nil), spy.seeds...)
	spy.mu.Unlock()
	if len(got) != 1 {
		t.Fatalf("重绘应只出一格，实际调用 %d 次", len(got))
	}
	if got[0] != 0 {
		t.Errorf("重绘不该带上存档的 seed，实际传了 %d", got[0])
	}
}

// noteSpy 记下发出的系统通知。
type noteSpy struct {
	mu    sync.Mutex
	notes []string
}

func (n *noteSpy) Notify(id, title, body string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.notes = append(n.notes, title+"|"+body)
}

func (n *noteSpy) all() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]string(nil), n.notes...)
}

// withNotes 建一个挂了通知探针的编排器。
func withNotes(t *testing.T) (*store.Store, *Runner, *noteSpy) {
	t.Helper()
	st, runner, _ := setup(t)
	spy := &noteSpy{}
	runner.bus.SetNotifier(spy)
	return st, runner, spy
}

// seedStory 建一个可跑的空故事。
func seedStory(t *testing.T, st *store.Store, title string) {
	t.Helper()
	if _, err := st.CreateProject("p1", "科普", "", ""); err != nil {
		t.Fatal(err)
	}
	story, err := st.CreateStory("p1", "s1", title, "命题", "")
	if err != nil {
		t.Fatal(err)
	}
	story.Storyboard = &model.Storyboard{Version: 1, DurationTargetS: 18}
	if err := st.SaveStory(story); err != nil {
		t.Fatal(err)
	}
}

func TestRun_跑到成片后发系统通知(t *testing.T) {
	st, runner, spy := withNotes(t)
	seedStory(t, st, "光合作用是怎么回事")

	runner.Run("p1", "s1", RunRequest{})
	waitIdle(t, runner, "s1")

	got := spy.all()
	if len(got) != 1 {
		t.Fatalf("跑完整条链路应发且只发一条通知，实际 %d 条：%v", len(got), got)
	}
	// 通知会出现在用户没看着应用的时候，必须自带足够的上下文——
	// 只说「完成了」而不说是哪个故事，等于没说
	if !strings.Contains(got[0], "光合作用是怎么回事") {
		t.Errorf("通知里应带上故事标题，实际：%s", got[0])
	}
}

// 单格重绘也走 Run，但那是几秒钟的事、用户就在界面前看着。
// 给它弹系统通知是纯噪音——通知一旦变成噪音，用户就会连同真正重要的那条一起关掉。
func TestRun_单格重绘不发系统通知(t *testing.T) {
	st, runner, spy := withNotes(t)
	seedStory(t, st, "光合作用是怎么回事")

	runner.Run("p1", "s1", RunRequest{})
	waitIdle(t, runner, "s1")

	after, _ := st.LoadStory("p1", "s1")
	if after.Storyboard == nil || len(after.Storyboard.Panels) == 0 {
		t.Fatal("首轮没有产出分镜")
	}
	before := len(spy.all())

	if err := runner.Run("p1", "s1", RunRequest{
		Stages: []string{model.StageImage},
		Panels: []string{after.Storyboard.Panels[0].PanelID},
		Force:  true,
	}); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, runner, "s1")

	if got := spy.all(); len(got) != before {
		t.Errorf("单格重绘不该发通知，却多出 %v", got[before:])
	}
}

// 取消是用户刚刚做出的动作，不需要再被系统通知告知一遍。
func TestRun_取消不发系统通知(t *testing.T) {
	st, runner, spy := withNotes(t)
	seedStory(t, st, "光合作用是怎么回事")
	story, _ := st.LoadStory("p1", "s1")
	story.Storyboard.DurationTargetS = 120 // 拉长，好在跑完前取消
	st.SaveStory(story)

	runner.Run("p1", "s1", RunRequest{})
	time.Sleep(20 * time.Millisecond)
	_ = runner.Cancel("s1")
	waitIdle(t, runner, "s1")

	if got := spy.all(); len(got) != 0 {
		t.Errorf("取消不该发通知，实际：%v", got)
	}
}

func TestWantsCompose(t *testing.T) {
	cases := []struct {
		name string
		req  RunRequest
		want bool
	}{
		{"默认跑到成片", RunRequest{}, true},
		{"显式 all", RunRequest{Stages: []string{"all"}}, true},
		{"只跑合成", RunRequest{Stages: []string{model.StageCompose}}, true},
		{"从配音跑到成片", RunRequest{Stages: []string{model.StageAudio, model.StageCompose}}, true},
		{"单格重绘", RunRequest{Stages: []string{model.StageImage}}, false},
		{"单句重录", RunRequest{Stages: []string{model.StageAudio}}, false},
		{"只重出分镜", RunRequest{Stages: []string{model.StageStoryboard}}, false},
	}
	for _, c := range cases {
		if got := wantsCompose(c.req); got != c.want {
			t.Errorf("%s：wantsCompose = %v，期望 %v", c.name, got, c.want)
		}
	}
}
