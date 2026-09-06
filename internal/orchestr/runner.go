package orchestr

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"

	"golang.org/x/sync/errgroup"

	"huaben-factory/internal/model"
	"huaben-factory/internal/pipeline"
	composerprov "huaben-factory/internal/provider/composer"
	imageprov "huaben-factory/internal/provider/image"
	textprov "huaben-factory/internal/provider/text"
	ttsprov "huaben-factory/internal/provider/tts"
	"huaben-factory/internal/store"
)

// Providers 是编排器依赖的外部能力。全部接口化，fake 与真实实现可互换。
type Providers struct {
	Text     textprov.Provider
	Image    imageprov.Provider
	TTS      ttsprov.Provider
	Composer composerprov.Provider
	// FfprobePath 为空时跳过实测，退回 Provider 给的参考时长。
	FfprobePath string

	// TTSVoice / TTSSpeed 是角色未绑定音色时的兜底。放在这里而非运行时查配置，
	// 是为了让编排层不依赖 config，也让设置页保存后的热替换一并生效。
	TTSVoice string
	TTSSpeed float64

	// PromptLang 决定绘图提示词与形象锚点的语言。
	PromptLang string

	// Render 同理：出图与成片的尺寸参数一律由配置决定，编排层不得写死。
	Render Render
}

// Render 是出图与成片的尺寸参数。
//
// 这些值曾直接写死在各阶段函数里（出图 768×576、成片 1920×1080、30fps），
// 于是设置页改了也不生效——出图尺寸尤其致命：Seedream 5.0 有像素下限，
// 写死的 768×576 会让每一格都被服务端拒绝。
type Render struct {
	PanelW, PanelH int
	VideoW, VideoH int
	FPS            int
	BurnSubs       bool
}

// withDefaults 兜住零值：测试里构造的 Providers 往往不填 Render。
func (r Render) withDefaults() Render {
	if r.PanelW <= 0 || r.PanelH <= 0 {
		r.PanelW, r.PanelH = 2560, 1440
	}
	if r.VideoW <= 0 || r.VideoH <= 0 {
		r.VideoW, r.VideoH = 1920, 1080
	}
	if r.FPS <= 0 {
		r.FPS = 30
	}
	return r
}

// Gates 是并发闸。生图与语音是网络 I/O，可小并发；
// 本地重活（ffmpeg 编码）必须串行，否则多故事同时渲染会打满机器。
type Gates struct {
	// Text 限住并发的编剧请求。多条故事同时运行时，此前会一起打 DeepSeek，
	// 更容易撞限流；容量固定为 2，不做成配置项——单人工具不值得多一个旋钮。
	Text  chan struct{}
	Image chan struct{}
	TTS   chan struct{}
	Local chan struct{}
}

func NewGates(image, tts int) *Gates {
	mk := func(n int) chan struct{} {
		if n < 1 {
			n = 1
		}
		return make(chan struct{}, n)
	}
	return &Gates{Text: mk(2), Image: mk(image), TTS: mk(tts), Local: mk(1)}
}

func (g *Gates) acquire(ch chan struct{}, ctx context.Context) error {
	select {
	case ch <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (g *Gates) release(ch chan struct{}) { <-ch }

// RunRequest 描述一次运行的范围。
type RunRequest struct {
	Stages []string `json:"stages"` // 空或 ["all"] 表示跑到成片
	Panels []string `json:"panels"` // 仅重跑这些格
	Lines  []string `json:"lines"`  // "p02/0" 形式
	Force  bool     `json:"force"`  // 忽略已完成状态
}

// Runner 是阶段状态机。同一故事同刻只允许一个 run。
type Runner struct {
	store *store.Store
	bus   *Bus
	prov  atomic.Pointer[Providers] // 设置页保存后可整组替换，无需重启
	gates *Gates

	mu      sync.Mutex
	running map[string]context.CancelFunc

	// saveWarn 保证「状态保存失败」这条提示一次运行只弹一次
	saveWarn sync.Once // storyID → 取消
}

func NewRunner(st *store.Store, bus *Bus, prov Providers, gates *Gates) *Runner {
	r := &Runner{store: st, bus: bus, gates: gates,
		running: map[string]context.CancelFunc{}}
	r.prov.Store(&prov)
	return r
}

// SetProviders 在设置页保存后热替换 Provider 组。
// 闸门容量不在此列：并发数由 channel 容量决定，运行中的 goroutine 持有旧 channel，
// 中途换会让容量漂移，故并发设置改动需重启生效（设置页已注明）。
func (r *Runner) SetProviders(p Providers) { r.prov.Store(&p) }

func (r *Runner) providers() *Providers { return r.prov.Load() }

// Run 异步执行。返回后台已启动，进度经事件推送。
func (r *Runner) Run(projectID, storyID string, req RunRequest) error {
	r.mu.Lock()
	if _, busy := r.running[storyID]; busy {
		r.mu.Unlock()
		return model.Errf(model.CodeConflict, "该故事已有任务在运行")
	}
	ctx, cancel := context.WithCancel(context.Background())
	r.running[storyID] = cancel
	r.mu.Unlock()

	go func() {
		defer func() {
			r.mu.Lock()
			delete(r.running, storyID)
			r.mu.Unlock()
			cancel()
		}()
		err := r.run(ctx, projectID, storyID, req)
		if ctx.Err() != nil {
			// 用户主动取消，不报错也不通知——他刚点的按钮，不需要被告知
			return
		}
		if err != nil {
			r.bus.Error(storyID, err)
		}
		if wantsCompose(req) {
			r.notifyFinished(projectID, storyID, err)
		}
	}()
	return nil
}

// wantsCompose 判断这轮是不是「跑到成片」，只有它才配得上一条系统通知。
//
// 单格重绘、单句重录也走 Run，但那是几秒钟的事，用户就在界面前看着，
// 给它们弹系统通知是纯噪音。判据取自 req 而非 targets()——后者要先读盘拿到
// 故事，而这里只需要知道意图。
func wantsCompose(req RunRequest) bool {
	if len(req.Stages) == 0 || req.Stages[0] == "all" {
		return true
	}
	return slices.Contains(req.Stages, model.StageCompose)
}

// notifyFinished 在整轮结束时发一条系统通知。
//
// 通知 ID 按故事固定：同一个故事重跑时替换掉上一条，而不是在通知中心里堆一摞。
func (r *Runner) notifyFinished(projectID, storyID string, runErr error) {
	name := storyID
	if st, err := r.store.LoadStory(projectID, storyID); err == nil && st.Title != "" {
		name = st.Title
	}
	id := "story-finished-" + storyID
	if runErr != nil {
		msg := runErr.Error()
		if ae, ok := runErr.(*model.AppError); ok {
			msg = ae.Message
		}
		r.bus.Notify(id, "成片失败", fmt.Sprintf("《%s》%s", name, msg))
		return
	}
	r.bus.Notify(id, "成片完成", fmt.Sprintf("《%s》已生成成片", name))
}

// Cancel 取消在跑的 run。context 会传播到所有在途 HTTP 请求与子进程。
func (r *Runner) Cancel(storyID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	cancel, ok := r.running[storyID]
	if !ok {
		return model.Errf(model.CodeNotFound, "该故事没有正在运行的任务")
	}
	cancel()
	return nil
}

func (r *Runner) IsRunning(storyID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.running[storyID]
	return ok
}

// targets 解析本次要跑的阶段：默认从首个未完成阶段跑到成片。
func targets(st *model.Story, req RunRequest) []string {
	if len(req.Stages) > 0 && req.Stages[0] != "all" {
		return req.Stages
	}
	start := st.FirstIncomplete()
	if req.Force || start == "" {
		return model.StageOrder
	}
	for i, n := range model.StageOrder {
		if n == start {
			return model.StageOrder[i:]
		}
	}
	return model.StageOrder
}

func (r *Runner) run(ctx context.Context, projectID, storyID string, req RunRequest) error {
	st, err := r.store.LoadStory(projectID, storyID)
	if err != nil {
		return err
	}
	p, err := r.store.Project(projectID)
	if err != nil {
		return err
	}
	dir := store.StoryDir(p.WorkDir, storyID)

	for _, stage := range targets(st, req) {
		if err := ctx.Err(); err != nil {
			return nil // 取消不算错误
		}
		// 缓存/已完成则跳过，但显式重跑（Force 或指定了 panels/lines）除外
		if !req.Force && len(req.Panels) == 0 && len(req.Lines) == 0 && st.Stage(stage).Settled() {
			continue
		}
		if !st.StageReady(stage) {
			break // 前置未满足，停在这里而非报错
		}

		r.setStage(st, stage, model.StageRunning)
		var stageErr error
		switch stage {
		case model.StageStoryboard:
			stageErr = r.runStoryboard(ctx, st)
		case model.StageImage:
			stageErr = r.runImage(ctx, st, dir, req.Panels)
		case model.StageAudio:
			stageErr = r.runAudio(ctx, st, dir, req.Lines)
		case model.StageTiming:
			stageErr = r.runTiming(ctx, st, dir)
		case model.StageCompose:
			stageErr = r.runCompose(ctx, st, dir)
		}
		if ctx.Err() != nil {
			r.setStage(st, stage, model.StagePending)
			return nil
		}
		if stageErr != nil {
			r.setStage(st, stage, model.StageFailed)
			st.Status = model.StatusPartial
			st.Error = stageErr.Error()
			_ = r.store.SaveStory(st)
			r.bus.Status(projectID, storyID, st.Status, stage, 0, 0)
			return stageErr
		}
		r.setStage(st, stage, model.StageDone)
		// 本步刚重跑过，它的下游产物就过期了。不作废的话，重跑「分镜画面」后
		// 界面仍显示成片已完成，而那个视频用的还是旧图。
		// 按依赖推导而非按顺序：image 与 audio 并列，重跑其一不该作废另一个。
		for _, n := range st.InvalidateDependents(stage) {
			r.bus.Stage(st.StoryID, n, model.StagePending)
		}
	}

	st.Status = statusOf(st)
	st.Error = ""
	if err := r.store.SaveStory(st); err != nil {
		return err
	}
	r.bus.Status(projectID, storyID, st.Status, "", 0, 0)
	return nil
}

func (r *Runner) setStage(st *model.Story, stage string, state model.StageState) {
	st.Stages[stage] = state
	if err := r.store.SaveStory(st); err != nil {
		// 不中断流水线：图片和音频已经在磁盘上，那才是花钱的部分，
		// 为一次 10KB 元数据写失败杀掉整个运行是更坏的选择。
		// 但也不能像从前那样静默吞掉——那会让磁盘上的阶段状态与实际产物不符，
		// 重启后表现为「图片明明在，步骤却显示未开始」。
		r.warnSaveFailed(err)
	}
	r.bus.Stage(st.StoryID, stage, state)
}

// warnSaveFailed 只提示一次。一次完整运行会写三十多次 story.json，
// 真出问题时逐次弹窗会把界面淹掉。
func (r *Runner) warnSaveFailed(err error) {
	r.saveWarn.Do(func() {
		r.bus.Toast("状态保存失败，重启后进度可能与实际产物不符：" + err.Error())
	})
}

func statusOf(st *model.Story) model.StoryStatus {
	switch {
	case !st.Stage(model.StageStoryboard).Settled():
		return model.StatusDraft
	case !st.Stage(model.StageImage).Settled() || !st.Stage(model.StageAudio).Settled():
		return model.StatusStoryboardReady
	case !st.Stage(model.StageTiming).Settled():
		return model.StatusAudioDone
	case !st.Stage(model.StageCompose).Settled():
		return model.StatusTimingReady
	default:
		return model.StatusDone
	}
}

// ── 各阶段 ──

func (r *Runner) runStoryboard(ctx context.Context, st *model.Story) error {
	// 与出图、配音一样过闸：多条故事同时运行时不再一起打 DeepSeek，
	// 否则更容易撞限流，而限流下的重试是要真金白银等退避的。
	if err := r.gates.acquire(r.gates.Text, ctx); err != nil {
		return err
	}
	defer r.gates.release(r.gates.Text)

	in := textprov.Input{
		Topic: st.Topic, Script: st.Script, DurationTargetS: 60,
		Lang: r.providers().PromptLang,
		OnRetry: func(attempt int, reason string) {
			r.bus.Toast(fmt.Sprintf("编剧第 %d 次重试：%s", attempt, reason))
		},
	}
	if st.Storyboard != nil {
		in.DurationTargetS = st.Storyboard.DurationTargetS
		in.AspectRatio, in.Style = st.Storyboard.AspectRatio, st.Storyboard.Style
	}
	sb, err := r.providers().Text.GenerateStoryboard(ctx, in)
	if err != nil {
		return err
	}
	if st.Title != "" {
		sb.Title = st.Title
	}
	r.assignVoicesWithModel(ctx, sb, r.providers().TTSVoice)
	st.Storyboard = sb
	return nil
}

// assignVoicesWithModel 先让编剧模型挑一轮，挑不动的再走本地规则。
//
// 为什么单开一次调用，而不是并进分镜那一次：分镜是整条链路最脆弱的一步，
// 在它的 JSON 里再加字段，一旦模型把 voice_id 写错，触发的是**整份剧本重生成**
// ——为了选音色赔上几分钟和一次完整创作。单开一次则输入只有一张小表、
// 输出只有几个 ID，失败了退回 Pick() 即可，剧本一个字都不动。
//
// 模型只有提议权：返回的 ID 必须在目录里、不得重复、不得撞旁白，
// 任何一条不满足就丢弃该条，交还给 Pick()。这与提示词那边同一个路子——
// 模型给素材，规则由代码保证。
func (r *Runner) assignVoicesWithModel(ctx context.Context, sb *model.Storyboard, narrator string) {
	if sb == nil {
		return
	}
	var pending []model.Character
	for _, c := range sb.Characters {
		if c.VoiceID == "" {
			pending = append(pending, c)
		}
	}
	if len(pending) == 0 {
		assignVoices(sb, narrator)
		return
	}

	picks, err := r.providers().Text.SelectVoices(ctx, pending, voiceOptions())
	if err != nil {
		// 不上报也不重试：这一步失败对用户毫无影响，本地匹配照常给出结果
		slog.Info("模型选音色未成功，退回本地匹配", "err", err)
	}

	if len(picks) > 0 {
		taken := map[string]bool{}
		if narrator != "" {
			taken[narrator] = true
		}
		for _, c := range sb.Characters {
			if c.VoiceID != "" {
				taken[c.VoiceID] = true
			}
		}
		for i := range sb.Characters {
			c := &sb.Characters[i]
			if c.VoiceID != "" {
				continue
			}
			id := picks[c.ID]
			// 三道校验：目录里有、没被占、不是旁白那把
			if id == "" || taken[id] || !ttsprov.Known(id) {
				continue
			}
			c.VoiceID = id
			taken[id] = true
		}
	}
	// 模型没覆盖到的、以及被校验刷掉的，一律回到本地规则
	assignVoices(sb, narrator)
}

// voiceOptions 把预置目录转成编剧包能接受的形状。
func voiceOptions() []textprov.VoiceOption {
	all := ttsprov.Catalog()
	out := make([]textprov.VoiceOption, 0, len(all))
	for _, v := range all {
		out = append(out, textprov.VoiceOption{
			ID: v.ID, Name: v.Name, Gender: v.Gender, Age: v.Age, Traits: v.Traits,
		})
	}
	return out
}

// assignVoices 依角色的择音线索，从预置目录里各配一把音色。
//
// 在分镜产出后就定，而不是等到配音那一步：角色页随即能看到并手动改，
// 不必先跑一遍配音才知道选了谁。已手动绑定过的角色不动——自动只做兜底。
//
// 旁白占用配置里的默认音色，并从候选池中排除，免得某个角色和旁白同声。
func assignVoices(sb *model.Storyboard, narrator string) {
	if sb == nil {
		return
	}
	used := map[string]bool{}
	if narrator != "" {
		used[narrator] = true
	}
	for i := range sb.Characters {
		if sb.Characters[i].VoiceID != "" {
			used[sb.Characters[i].VoiceID] = true
		}
	}
	for i := range sb.Characters {
		c := &sb.Characters[i]
		if c.VoiceID != "" {
			continue
		}
		v := ttsprov.Pick(ttsprov.Hint{
			Gender:  c.Gender,
			Age:     c.Age,
			Persona: c.Persona,
			Desc:    c.Appearance,
		}, used, c.ID)
		c.VoiceID = v.ID
		used[v.ID] = true
	}
}

func (r *Runner) runImage(ctx context.Context, st *model.Story, dir string, only []string) error {
	sb := st.Storyboard
	if sb == nil {
		return model.Errf(model.CodeSchemaInvalid, "缺少故事板")
	}
	rd := r.providers().Render.withDefaults()
	w, h := rd.PanelW, rd.PanelH
	if sb.AspectRatio == model.AspectPortrait {
		w, h = h, w
	}
	sel := selection(only)

	g, gctx := errgroup.WithContext(ctx)
	var mu sync.Mutex
	var failed int
	for i := range sb.Panels {
		i := i
		pn := &sb.Panels[i]
		if !sel(pn.PanelID) {
			continue
		}
		g.Go(func() error {
			if err := r.gates.acquire(r.gates.Image, gctx); err != nil {
				return nil
			}
			defer r.gates.release(r.gates.Image)

			r.bus.Panel(PanelEvent{StoryID: st.StoryID, PanelID: pn.PanelID, State: "running"})
			out := filepath.Join(dir, "panels", pn.PanelID+".png")
			// 不复用上次存下的 seed：钉住它意味着重绘会拿回同一张图，
			// 而「重绘」的全部意义就是换一张。传 0 让 Provider 每次现取随机种子。
			seed := int64(0)
			res, err := r.providers().Image.GeneratePanel(gctx, imageprov.Request{
				PromptEN: pn.VisualPromptEN, Negative: pn.NegativePrompt,
				Width: w, Height: h, Seed: seed, OutPath: out,
				// 限流退避可能等十几秒，把重试次数报上去，界面才分得清
				// 「在等重试」与「卡死了」
				OnRetry: func(attempt int, reason string) {
					r.bus.Panel(PanelEvent{StoryID: st.StoryID, PanelID: pn.PanelID,
						State: "running", Attempt: attempt, Error: reason})
				},
			})
			if err != nil {
				// 单格失败不中断整条流水线（PRD FR-7.6）
				mu.Lock()
				failed++
				mu.Unlock()
				r.bus.Panel(PanelEvent{StoryID: st.StoryID, PanelID: pn.PanelID,
					State: "failed", Error: err.Error()})
				return nil
			}
			mu.Lock()
			// 用 Provider 返回的实际路径：不同后端的图像格式不同（Seedream 返回 JPEG）
			rel := filepath.Join("panels", filepath.Base(res.Path))
			pn.ImageFile = rel
			pn.ImageBackend = res.Backend
			// 只记不用：出图后留个凭据，排查「这格当时是怎么画出来的」时有据可查
			pn.Seed = &res.SeedUsed
			mu.Unlock()
			// 事件必须带上图片路径：故事板要到整个阶段收尾才落盘并回传前端，
			// 不带路径的话，已画完的格子得等全部画完才显示得出来。
			r.bus.Panel(PanelEvent{StoryID: st.StoryID, PanelID: pn.PanelID, State: "done",
				ImageURL: rel, Seed: &res.SeedUsed})
			return nil
		})
	}
	_ = g.Wait()
	if failed > 0 {
		return model.Errf(model.CodeInternal, "%d 格出图失败", failed)
	}
	return nil
}

func (r *Runner) runAudio(ctx context.Context, st *model.Story, dir string, only []string) error {
	// 补配音色：分镜产出时就该配好，但早于该功能生成的故事、以及编剧漏给线索的
	// 角色都会是空的。在这里兜一次，免得非要重跑一遍分镜才能拿到逐角色音色。
	assignVoices(st.Storyboard, r.providers().TTSVoice)

	sb := st.Storyboard
	if sb == nil {
		return model.Errf(model.CodeSchemaInvalid, "缺少故事板")
	}
	sel := selection(only)

	g, gctx := errgroup.WithContext(ctx)
	var mu sync.Mutex
	var failed int
	for pi := range sb.Panels {
		for li := range sb.Panels[pi].Lines {
			pi, li := pi, li
			pn, ln := &sb.Panels[pi], &sb.Panels[pi].Lines[li]
			key := LineKey(pn.PanelID, li)
			if !sel(key) {
				continue
			}
			g.Go(func() error {
				if err := r.gates.acquire(r.gates.TTS, gctx); err != nil {
					return nil
				}
				defer r.gates.release(r.gates.TTS)

				r.bus.Line(LineEvent{StoryID: st.StoryID, LineKey: key, State: "running"})
				rel := filepath.Join("audio", fmt.Sprintf("%s_%s_%d.wav", ln.Speaker, pn.PanelID, li))
				out := filepath.Join(dir, rel)
				// 说话人标识（narrator / 角色 id）**不是**音色标识：
				// 角色未绑定音色时退回配置的默认音色，绝不把 speaker 当音色传下去。
				prov := r.providers()
				voice := prov.TTSVoice
				if c := sb.Character(ln.Speaker); c != nil && c.VoiceID != "" {
					voice = c.VoiceID
				}
				speed := prov.TTSSpeed
				if speed <= 0 {
					speed = 1.0
				}
				res, err := prov.TTS.Synthesize(gctx, ttsprov.Request{
					Text: ln.Text, VoiceID: voice, Speed: speed, OutPath: out,
				})
				if err != nil {
					mu.Lock()
					failed++
					mu.Unlock()
					r.bus.Line(LineEvent{StoryID: st.StoryID, LineKey: key,
						State: "failed", Error: err.Error()})
					return nil
				}
				// 一律以 Provider 实际写出的路径为准：请求里的 OutPath 只是建议，
				// Provider 会按自己的输出格式改扩展名（openspeech 出的是 mp3）。
				// 沿用请求路径会让 ffprobe 量到不存在或上一次遗留的文件——
				// 表现为时长为 0，或诡异地量到旧值，而合成阶段也会混错音轨。
				actual := res.Path
				if actual == "" {
					actual = out
				}
				relActual, rerr := filepath.Rel(dir, actual)
				if rerr != nil {
					relActual = rel
				}

				// 时长以 ffprobe 实测为准，Provider 给的只是参考值
				d := res.DurationS
				if r.providers().FfprobePath != "" {
					if probed, perr := pipeline.ProbeDuration(gctx, r.providers().FfprobePath, actual); perr == nil {
						d = probed
					}
				}
				mu.Lock()
				ln.AudioFile = relActual
				ln.DurationS = &d
				mu.Unlock()
				// 与出图同理：音频路径要随事件带回，否则合成完的句子得等整步跑完
				// 才试听得了
				r.bus.Line(LineEvent{StoryID: st.StoryID, LineKey: key, State: "done",
					AudioURL: relActual, DurationS: &d})
				return nil
			})
		}
	}
	_ = g.Wait()
	if failed > 0 {
		return model.Errf(model.CodeInternal, "%d 句合成失败", failed)
	}
	return nil
}

func (r *Runner) runTiming(ctx context.Context, st *model.Story, dir string) error {
	pipeline.BuildTimeline(st.Storyboard)
	if err := pipeline.WriteSRT(dir, st.Storyboard); err != nil {
		return err
	}
	return pipeline.WriteCaptions(dir, st.Storyboard)
}

// runCompose 受本地闸约束（并发 1）：ffmpeg 编码是 CPU 独占的，
// 多故事同时渲染会打满机器。
func (r *Runner) runCompose(ctx context.Context, st *model.Story, dir string) error {
	if r.providers().Composer == nil {
		return model.Errf(model.CodeFfmpegMissing, "未配置合成器")
	}
	if err := r.gates.acquire(r.gates.Local, ctx); err != nil {
		return nil
	}
	defer r.gates.release(r.gates.Local)

	r.bus.Compose(ComposeEvent{StoryID: st.StoryID, State: "running", Progress: 0})
	rd := r.providers().Render.withDefaults()
	w, h := rd.VideoW, rd.VideoH
	if st.Storyboard != nil && st.Storyboard.AspectRatio == model.AspectPortrait {
		w, h = h, w
	}
	var lastPct int
	res, err := r.providers().Composer.Compose(ctx, composerprov.Request{
		Story: st, Dir: dir, Width: w, Height: h, FPS: rd.FPS, BurnSubs: rd.BurnSubs,
	}, func(p float64) {
		// 事件按 2% 粒度节流，避免高频事件淹没前端
		if pct := int(p * 100); pct >= lastPct+2 || pct >= 100 {
			lastPct = pct
			r.bus.Compose(ComposeEvent{StoryID: st.StoryID, State: "running", Progress: p})
		}
	})
	if err != nil {
		return err
	}
	// 路径以合成器实际写出的为准，不在这里另写一份——两处各写一遍必然漂移
	rel := filepath.Join("output", "project.mp4")
	if res != nil && res.Path != "" {
		if r, rerr := filepath.Rel(dir, res.Path); rerr == nil {
			rel = r
		}
	}
	poster := ""
	if res != nil && res.PosterPath != "" {
		if pr, perr := filepath.Rel(dir, res.PosterPath); perr == nil {
			poster = pr
		}
	}
	r.bus.Compose(ComposeEvent{StoryID: st.StoryID, State: "done", Progress: 1,
		VideoURL: rel, PosterURL: poster})
	return nil
}

// selection 返回一个判定器：only 为空时全选，否则只选列表内的。
func selection(only []string) func(string) bool {
	if len(only) == 0 {
		return func(string) bool { return true }
	}
	set := make(map[string]bool, len(only))
	for _, k := range only {
		set[k] = true
	}
	return func(k string) bool { return set[k] }
}
