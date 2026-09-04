// hbfctl 是无头验证入口。
//
// 存在的理由：工作台 UI（M4）尚未实现，GUI 里点不到流水线与连通性自检，
// 但这些能力已经可用且需要能被手动验证。它读写与 GUI **完全相同**的
// ~/.huaben-factory 数据目录与凭据，因此这里验证过的配置，GUI 直接可用。
//
//	hbfctl doctor              查看配置就绪度并逐条做连通性自检
//	hbfctl secret <键>          从标准输入读取密钥写入钥匙串（不进 shell 历史）
//	hbfctl run "<主题>"         跑一条故事直到成片，实时打印各阶段进度
//	hbfctl -demo run "<主题>"   同上，但强制走演示后端：不联网、不计费
//	hbfctl -force run "<主题>"  忽略已完成状态从头重跑
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"huaben-factory/internal/config"
	"huaben-factory/internal/model"
	"huaben-factory/internal/orchestr"
	"huaben-factory/internal/store"
)

// demo 强制三条通道走演示后端。做成内存里的覆盖而非改 settings.json，
// 是因为改文件再还原一旦中途失败（Ctrl-C、崩溃）就会把用户的真实配置留在演示态。
var (
	demo  = flag.Bool("demo", false, "强制走演示后端：不联网、不计费，用于验证链路本身")
	force = flag.Bool("force", false, "忽略已完成状态，从头重跑（否则只续跑未完成的阶段）")
)

func main() {
	flag.Usage = usage
	flag.Parse()
	if flag.NArg() == 0 {
		usage()
		os.Exit(2)
	}

	var err error
	switch flag.Arg(0) {
	case "doctor":
		err = doctor()
	case "secret":
		err = setSecret(flag.Arg(1))
	case "run":
		err = run(flag.Arg(1))
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "\n✗ %v\n", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `话本工厂 · 无头验证入口

用法：
  hbfctl doctor            查看各通道就绪度并做连通性自检（不产生计费）
  hbfctl secret <键>       从标准输入读取密钥写入钥匙串
                           键：deepseek_api_key | ark_api_key | ark_gateway_key
  hbfctl run "<主题>"      跑一条故事直到成片

选项：
  -demo                    强制走演示后端（不联网、不计费），用于验证链路本身。
                           仅在内存中生效，不会改动 settings.json。
  -force                   忽略已完成状态，从头重跑。默认只续跑未完成的阶段。

数据目录与 GUI 共用 ~/.huaben-factory，此处配好的凭据 GUI 直接可用。
`)
}

// open 复刻 GUI 的 bootstrap 过程，确保两者看到的是同一份状态。
func open() (*store.Store, *config.Settings, *orchestr.Runner, *orchestr.Bus, error) {
	paths, err := store.NewPaths()
	if err != nil {
		return nil, nil, nil, nil, err
	}
	cfg := config.New(paths)
	if err := cfg.Load(); err != nil {
		return nil, nil, nil, nil, err
	}
	if *demo {
		// 只改内存中的这份快照，不落盘
		cfg.Override(map[string]string{
			config.KeyTextBackend:  "fake",
			config.KeyImageBackend: "fake",
			config.KeyTTSEngine:    "fake",
		})
	}
	st := store.New(paths)
	if err := st.Load(); err != nil {
		return nil, nil, nil, nil, err
	}
	bus := orchestr.NewBus()
	prov, _ := orchestr.BuildProviders(context.Background(), cfg)
	gates := orchestr.NewGates(
		cfg.Int(config.KeyImageConcurrency, 2),
		cfg.Int(config.KeyTTSConcurrency, 2),
	)
	return st, cfg, orchestr.NewRunner(st, bus, prov, gates), bus, nil
}

func doctor() error {
	st, cfg, _, _, err := open()
	if err != nil {
		return err
	}
	fmt.Printf("数据目录    %s\n", st.Paths().Root)
	fmt.Printf("密钥存储    %s\n", cfg.SecretStorage())
	fmt.Printf("出图尺寸    %d×%d\n\n",
		cfg.Int(config.KeyPanelWidth, 0), cfg.Int(config.KeyPanelHeight, 0))

	prov, ready := orchestr.BuildProviders(context.Background(), cfg)
	for _, w := range ready.Warnings {
		fmt.Printf("  ! %s\n", w)
	}
	if len(ready.Warnings) > 0 {
		fmt.Println()
	}

	// 探针一律选择不计费的调用；耗时打出来是为了能一眼看出"没有真的去出图"
	channels := []struct {
		name  string
		ready bool
		p     any
	}{
		{"文本 · 剧本分镜", ready.Text, prov.Text},
		{"图像 · 分镜绘制", ready.Image, prov.Image},
		{"语音 · 台词配音", ready.TTS, prov.TTS},
	}
	ctx := context.Background()
	failed := 0
	for _, c := range channels {
		if !c.ready || c.p == nil {
			fmt.Printf("  ○ %s  未配置\n", c.name)
			failed++
			continue
		}
		pr, ok := c.p.(interface{ Probe(context.Context) error })
		if !ok {
			fmt.Printf("  ○ %s  演示模式，无需检测\n", c.name)
			continue
		}
		start := time.Now()
		if err := pr.Probe(ctx); err != nil {
			fmt.Printf("  ✗ %s  %v\n", c.name, err)
			failed++
			continue
		}
		fmt.Printf("  ✓ %s  连通（%.1fs）\n", c.name, time.Since(start).Seconds())
	}
	if ready.Compose {
		fmt.Println("  ✓ 合成 · 成片输出  FFmpeg 与中文字体就绪")
	} else {
		fmt.Println("  ✗ 合成 · 成片输出  FFmpeg 不可用")
		failed++
	}

	fmt.Println()
	if failed > 0 {
		return fmt.Errorf("%d 条通道不可用，成片流程无法跑通", failed)
	}
	fmt.Println("全部通道就绪。")
	return nil
}

func setSecret(key string) error {
	valid := map[string]bool{
		config.SecretDeepSeekKey: true,
		config.SecretArkKey:      true,
		config.SecretArkGateway:  true,
	}
	if !valid[key] {
		return fmt.Errorf("未知的密钥键 %q；可用：deepseek_api_key、ark_api_key、ark_gateway_key", key)
	}
	_, cfg, _, _, err := open()
	if err != nil {
		return err
	}

	// 从标准输入读，避免密钥出现在 shell 历史与进程列表里
	fmt.Fprintf(os.Stderr, "粘贴 %s 后回车：", key)
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && strings.TrimSpace(line) == "" {
		return err
	}
	v := strings.TrimSpace(line)
	if v == "" {
		return fmt.Errorf("值为空，未写入")
	}
	if err := cfg.Set(map[string]string{key: v}); err != nil {
		return err
	}
	fmt.Printf("\n已写入 %s（%s）：%s\n", key, cfg.SecretStorage(), config.Mask(cfg.Secret(key)))
	return nil
}

// printer 把总线事件打成人能读的进度行。
type printer struct{ start time.Time }

func (p printer) Emit(topic string, data any) {
	if topic != orchestr.TopicStoryStatus && !strings.HasPrefix(topic, "story:") {
		return
	}
	el := time.Since(p.start).Seconds()
	switch v := data.(type) {
	case orchestr.StageEvent:
		fmt.Printf("[%6.1fs] 阶段 %-10s %s\n", el, v.Stage, v.State)
	case orchestr.PanelEvent:
		if v.Error != "" {
			fmt.Printf("[%6.1fs]   分镜 %s %s：%s\n", el, v.PanelID, v.State, v.Error)
		} else if v.State != "queued" {
			fmt.Printf("[%6.1fs]   分镜 %s %s\n", el, v.PanelID, v.State)
		}
	case orchestr.LineEvent:
		switch {
		case v.Error != "":
			fmt.Printf("[%6.1fs]   台词 %s %s：%s\n", el, v.LineKey, v.State, v.Error)
		case v.DurationS != nil:
			fmt.Printf("[%6.1fs]   台词 %s %s（%.2fs）\n", el, v.LineKey, v.State, *v.DurationS)
		}
	case orchestr.ComposeEvent:
		if v.State == "running" {
			fmt.Printf("\r[%6.1fs]   合成 %.0f%%", el, v.Progress*100)
			return
		}
		fmt.Printf("\r[%6.1fs]   合成 %s        \n", el, v.State)
	case orchestr.ErrorEvent:
		fmt.Printf("[%6.1fs] ✗ %s：%s\n", el, v.Code, v.Message)
	}
}

func run(topic string) error {
	if strings.TrimSpace(topic) == "" {
		return fmt.Errorf(`需要一个主题，例如：hbfctl run "光合作用是怎么回事"`)
	}
	st, cfg, runner, bus, err := open()
	if err != nil {
		return err
	}
	_, ready := orchestr.BuildProviders(context.Background(), cfg)
	if !ready.Text {
		return fmt.Errorf("文本通道不可用，无从生成分镜；先跑 hbfctl doctor")
	}
	bus.SetEmitter(printer{start: time.Now()})

	// 固定 ID：反复验证时复用同一条故事，产物就地覆盖，不会堆一堆垃圾项目
	const projectID, storyID = "hbfctl", "verify"
	if _, err := st.Project(projectID); err != nil {
		if _, err := st.CreateProject(projectID, "命令行验证", "hbfctl 使用的项目", ""); err != nil {
			return err
		}
	}
	story, err := st.LoadStory(projectID, storyID)
	if err != nil {
		story, err = st.CreateStory(projectID, storyID, topic, topic, "")
		if err != nil {
			return err
		}
	} else {
		// 换主题即从头重跑；沿用旧主题则续跑未完成的阶段
		if story.Topic != topic {
			story.Topic, story.Title = topic, topic
			story.InvalidateFrom(model.StageStoryboard)
			if err := st.SaveStory(story); err != nil {
				return err
			}
		}
	}

	proj, err := st.Project(projectID)
	if err != nil {
		return err
	}
	dir := store.StoryDir(proj.WorkDir, storyID)
	fmt.Printf("故事目录 %s\n主题     %s\n\n", dir, topic)

	// Ctrl-C 走正常取消路径：已完成的阶段保留，运行中的回到 pending
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sig
		fmt.Println("\n收到中断，正在取消……")
		_ = runner.Cancel(storyID)
	}()

	if err := runner.Run(projectID, storyID, orchestr.RunRequest{Force: *force}); err != nil {
		return err
	}
	for runner.IsRunning(storyID) {
		time.Sleep(200 * time.Millisecond)
	}

	story, err = st.LoadStory(projectID, storyID)
	if err != nil {
		return err
	}
	fmt.Println()
	for _, stage := range []string{model.StageStoryboard, model.StageImage,
		model.StageAudio, model.StageTiming, model.StageCompose} {
		fmt.Printf("  %-10s %s\n", stage, story.Stages[stage])
	}
	if story.Stages[model.StageCompose] != model.StageDone {
		return fmt.Errorf("未跑到成片；上面的阶段状态指出卡在哪一步")
	}
	video := filepath.Join(dir, "output", "project.mp4")
	info, err := os.Stat(video)
	if err != nil {
		return fmt.Errorf("阶段标记为完成，但成片不在 %s：%w", video, err)
	}
	fmt.Printf("\n成片 %s（%.1f MB）\n", video, float64(info.Size())/(1<<20))
	fmt.Printf("播放 open %q\n", video)
	return nil
}
