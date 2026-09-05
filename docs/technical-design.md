# 话本工厂 —— 技术方案（Technical Design）

| 项目 | 内容 |
|---|---|
| 文档版本 | v1.0（草案） |
| 关联文档 | [需求文档 PRD v1.0](./requirements.md) · [重构迁移映射](./migration.md) |
| 适用范围 | 概要设计 + 关键模块详细设计；实现细节以本文为准 |
| 技术栈 | **Wails v3（Beta）** + Go 1.25+ + Vue 3 + TypeScript + Vite + Pinia |
| 版本基线 | `github.com/wailsapp/wails/v3` **v3.0.0-beta.16**（2026-08-29 发布，beta 迭代节奏约 1–2 天一版）；CLI 为 `wails3` |

> **标注约定**：带 **[待复核]** 的条目为第三方 API 的具体端点/字段/鉴权形态，需在接入 spike 中以服务商官方文档实测确认后再冻结实现。

---

## 1. 设计目标与约束

1. **单二进制交付**：一个可执行文件 + 一个外部依赖（系统 ffmpeg），无 Python / Node / 模型权重。
2. **零本地推理**：图像与语音全部走在线 API；本机只做 JSON 编排、位图绘制与 ffmpeg 编码。
3. **进程内编排**：没有 HTTP 服务、没有端口、没有独立后端进程；Go 逻辑通过 Wails v3 的 Service 绑定直接暴露给 Vue。
4. **全链路断点续跑**：产物按 panel/line 粒度不可变，缓存命中即跳过；进程被强杀后状态可恢复。
5. **磁盘格式兼容**：目录布局与 JSON 结构与旧项目 `whiteboard-video` 保持一致，旧数据可直接打开。
6. **失败可局部修复**：单格/单句失败不污染其它产物。

---

## 2. 总体架构

### 2.1 分层

v3 用 **Service（服务）** 取代了 v2 的"绑定一个大 App 结构体"。每个 Service 是普通 Go struct，
自带 `ServiceStartup` / `ServiceShutdown` 生命周期钩子，注册后自动生成前端绑定。
本项目按领域切成 5 个 Service，取代旧版 FastAPI 的 5 组路由。

```
┌──────────────────────── 前端 (WebView) ────────────────────────┐
│ Vue 3 + TS + Vite + Pinia + Vue Router + @wailsio/runtime      │
│  views/  ProjectsView · StoriesView · StoryWorkbench · Settings│
│  bindings/  ← wails3 generate bindings 自动生成（按服务分目录）   │
└───────────┬───────────────────────────────┬────────────────────┘
            │ ① Service 方法调用              │ ② Events（Go→前端）
            │   import { RunStory } from      │   import { Events } from
            │   './bindings/huaben-factory/…'  │   '@wailsio/runtime'
            │                                │  ③ Service Route（HTTP）
            │                                │   http://wails.localhost/artifacts/…
┌───────────▼───────────────────────────────▼────────────────────┐
│ 服务层 internal/services  ── 注册进 application.Options.Services │
│   ProjectService · StoryService · ConfigService                  │
│   VoiceService   · SystemService · ArtifactService(Route)        │
├─────────────────────────────────────────────────────────────────┤
│ 编排层 internal/orchestr                                        │
│   Runner（阶段状态机）· Gate（并发闸）· Bus（事件广播）             │
├─────────────────────────────────────────────────────────────────┤
│ 领域服务 internal/pipeline                                       │
│   Storyboard(M2) · Image(M3) · Speech(M4) · Timing(M5) · Compose(M6) │
├─────────────────────────────────────────────────────────────────┤
│ Provider 层 internal/provider（接口化，配置切换）                  │
│   text/deepseek   image/seedream   tts/volc · tts/localhttp      │
│   composer/ffmpeg（+ internal/render 字幕位图渲染）                │
├─────────────────────────────────────────────────────────────────┤
│ 基础设施 internal/store（registry/project/story/cache）           │
│   internal/config（settings + keyring）· internal/ffbin（探测）    │
│   internal/logx（slog 滚动日志）                                  │
└─────────────────────────────────────────────────────────────────┘
        │ HTTPS                                    │ 子进程
        ▼                                          ▼
  DeepSeek · Seedream(Ark) · 火山语音            ffmpeg / ffprobe
```

> **命名区分**：`internal/services` 是"对前端暴露的 Wails Service"（薄门面层）；
> `internal/pipeline` 是"业务领域服务"（M2–M6 的实际逻辑）。后者不 import Wails，可独立单测。

**为什么这样分**：v3 的 Service 会把**所有导出方法**自动生成绑定给前端。
把领域逻辑直接注册成 Service 会把大量内部方法暴露出去，所以领域逻辑留在 `internal/pipeline`
（不导出给前端），只有 `internal/services` 里刻意设计过的方法集合才是前端 API。

### 2.2 进程与并发模型

单进程。Wails 主线程跑 WebView 事件循环，业务全在 goroutine。

```
main
 ├── Wails 事件循环（UI 线程）
 ├── Runner（每个运行中的故事一个 goroutine）
 │     ├── stage: storyboard   （串行，1 次 API）
 │     ├── stage: image  ─┐ errgroup，受 imageGate（默认 2）
 │     ├── stage: audio  ─┘ errgroup，受 ttsGate（默认 2）   ← image/audio 并行
 │     ├── stage: timing      （本地，快）
 │     └── stage: compose     （受 localGate = 1，exec ffmpeg 子进程）
 └── Bus（事件扇出到 app.Event.Emit）
```

闸门用 `golang.org/x/sync/semaphore`：

| 闸门 | 默认 | 保护对象 |
|---|---|---|
| `imageGate` | 2 | Seedream 并发（兼顾限流与风格稳定） |
| `ttsGate` | 2 | 在线 TTS 并发 |
| `localGate` | 1 | ffmpeg 编码（CPU 独占，防止多故事同时渲染打满机器） |

**取消**：每个故事的 run 持有一个 `context.CancelFunc`，存在 `Runner.running[storyID]`。取消时 context 传播到所有在途 HTTP 请求（`http.NewRequestWithContext`）与 ffmpeg 子进程（`exec.CommandContext`）。

**互斥**：同一 story 同刻只允许一个 run（`Runner` 内 map + mutex）；不同 story 可并行。

### 2.3 端到端时序

```
Vue  ──ProjectService.Create({name, workDir})──▶ Go  （workDir 由原生对话框选出）
     ◀── Project ──
Vue  ──StoryService.Create(pid, CreateStoryIn)──▶ Go → 建目录 + story.json
     ◀── Story ──
Vue  ──StoryService.Run(pid, sid, {stages:["all"]})──▶ Runner（异步返回 runID）
                                    │
   Events.On("story:"+sid) ◀────────┤ stage / panel / line / compose / error / done
                                    │
     (1) StoryboardService  → DeepSeek → storyboard.json（Schema 校验，失败重试 ≤2）
     (2) ImageService ∥ SpeechService
           逐格 Seedream  → panels/pXX.png    ；逐句 火山TTS → audio/*.wav
     (3) TimingService     → ffprobe 实测 → subtitle.srt + captions.json
     (4) ComposeService    → 字幕位图 + ffmpeg → output/project.mp4（进度回传）
     (5) story.json status=done，广播终态事件
```

---

## 3. 工程目录

由 `wails3 init -n huaben-factory -t vue` 生成骨架（`-t vue` 默认就是 TypeScript），再按下面补齐：

```
huaben-factory/
├── docs/                      # 本套文档
├── main.go                    # application.New(...) + 注册 Services + 建窗口 + Run
├── go.mod                     # go 1.25；github.com/wailsapp/wails/v3 v3.0.0-beta.x
├── Taskfile.yml               # v3 用 Task 作为构建系统（wails3 build/package 是它的包装）
├── build/                     # 构建资产（wails3 生成，可改）
│   ├── appicon.png            # 源图标 → generate icons 产出 icns / ico
│   ├── config.yml             # 应用名、Bundle ID、版本、作者
│   ├── Taskfile.yml
│   ├── darwin/                # Info.plist · entitlements.plist · Taskfile.yml(签名/公证/DMG)
│   │   ├── icons.icns  dmg-background.png  dmg-file-icon.icns
│   └── windows/               # info.json(版本信息) · icon.ico · Taskfile.yml(签名)
│       └── nsis/project.nsi   # NSIS 安装器脚本
├── bin/                       # 构建产物（.app / .exe / 安装包）
├── internal/
│   ├── services/              # ★ 注册给 Wails 的服务（前端 API 面）
│   │   ├── project_service.go   # 项目 CRUD
│   │   ├── story_service.go     # 故事 CRUD / Run / 单步重跑
│   │   ├── config_service.go    # 配置读写 / 连通性测试
│   │   ├── voice_service.go     # 在线音色列表 / 试听
│   │   ├── system_service.go    # 目录选择 / 在文件夹中显示 / ffmpeg 状态 / 打开日志目录
│   │   └── artifact_service.go  # ServeHTTP + Route:"/artifacts"（图片/音频/视频）
│   ├── orchestr/              # runner.go / stages.go / gate.go / bus.go
│   ├── pipeline/              # storyboard.go / image.go / speech.go / timing.go / compose.go
│   ├── model/                 # 纯数据结构（Project/Story/Storyboard/Panel/Line）
│   ├── store/                 # registry.go / project_store.go / story_store.go / cache.go
│   ├── provider/
│   │   ├── text/              # iface.go / deepseek.go / fake.go
│   │   ├── image/             # iface.go / seedream.go / fake.go
│   │   ├── tts/               # iface.go / volc.go / localhttp.go / fake.go
│   │   └── composer/          # iface.go / ffmpeg.go / fake.go
│   ├── render/                # 字幕位图渲染（gg + 内嵌字体）
│   ├── ffbin/                 # ffmpeg/ffprobe 探测与编码器能力检测
│   ├── config/                # settings.go / secrets.go（keyring）
│   ├── prompt/                # 风格锚点、system prompt、文本规整规则
│   └── logx/                  # slog + 滚动文件
├── assets/fonts/              # 内嵌中文字体（字幕渲染用）
└── frontend/
    ├── index.html  vite.config.ts  package.json
    ├── bindings/              # ★ wails3 generate bindings 自动生成（勿手改，入 .gitignore 或提交均可）
    │   └── huaben-factory/
    │       ├── projectservice/  storyservice/  configservice/ …
    └── src/
        ├── main.ts  App.vue  router/  styles/
        ├── views/   ProjectsView.vue  StoriesView.vue
        │            StoryWorkbench.vue  SettingsView.vue  SetupWizard.vue
        ├── components/
        │   ├── workbench/ StepStoryboard.vue StepPanels.vue StepAudio.vue
        │   │              StepTimeline.vue   StepExport.vue
        │   ├── PanelCard.vue LineRow.vue AudioPlayer.vue TimelineTrack.vue
        │   └── common/    StatusBadge.vue EmptyState.vue ProgressBar.vue
        ├── stores/  projects.ts story.ts config.ts events.ts
        └── api/     index.ts（对 bindings 的薄封装 + 错误码解析）
```

**分层纪律**：只有 `internal/services` 被注册进 `application.Options.Services`；
`internal/pipeline` 与 `internal/provider` 不 import Wails，可脱离 GUI 单测，也便于日后加 CLI。

### 3.1 main.go 骨架

```go
package main

import (
    "embed"
    "log"

    "github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
    deps := bootstrap()   // 配置、store、provider 工厂、编排器

    app := application.New(application.Options{
        Name:        "话本工厂",
        Description: "白板漫画视频生成器",
        Assets: application.AssetOptions{
            Handler: application.AssetFileServerFS(assets),
        },
        Services: []application.Service{
            application.NewService(services.NewProjectService(deps)),
            application.NewService(services.NewStoryService(deps)),
            application.NewService(services.NewConfigService(deps)),
            application.NewService(services.NewVoiceService(deps)),
            application.NewService(services.NewSystemService(deps)),
            application.NewServiceWithOptions(
                services.NewArtifactService(deps),
                application.ServiceOptions{Route: "/artifacts"},
            ),
        },
        SingleInstance: &application.SingleInstanceOptions{
            UniqueID: "com.huaben.factory",
            OnSecondInstanceLaunch: func(d application.SecondInstanceData) {
                if w := app.Window.Current(); w != nil { w.Show(); w.Focus() }
            },
        },
    })
    deps.SetApp(app)   // 让编排器能 app.Event.Emit

    app.Window.NewWithOptions(application.WebviewWindowOptions{
        Title:     "话本工厂",
        Width:     1280,
        Height:    840,
        MinWidth:  1100,
        MinHeight: 720,
    })

    if err := app.Run(); err != nil {
        log.Fatal(err)
    }
}
```

## 4. 前后端通信

v3 提供三条通道，正好对应旧版 FastAPI 的三种交互：**方法调用（替代 REST）**、
**事件（替代 SSE）**、**Service Route（替代静态文件端点）**。

### 4.1 Service 方法调用（替代 REST）

`wails3 generate bindings` 为每个 Service 的导出方法生成 TS 绑定，输出到
`frontend/bindings/<应用名>/<服务名小写>/`，前端直接 import 调用，返回 Promise。

| 旧 REST | 新 Service 方法 |
|---|---|
| `POST /api/projects` | `ProjectService.Create(in CreateProjectIn) (*Project, error)` |
| `GET /api/projects` | `ProjectService.List() ([]ProjectView, error)` |
| `DELETE /api/projects/{pid}` | `ProjectService.Delete(pid, confirmName string) error`（`confirmName` 须与项目名完全匹配） |
| —（新增） | `ProjectService.Update(pid string, in UpdateProjectIn) (*Project, error)`（仅 name / description） |
| `POST /api/projects/{pid}/stories` | `StoryService.Create(pid string, in CreateStoryIn) (*Story, error)` |
| `GET …/stories/{sid}` | `StoryService.Get(pid, sid string) (*Story, error)` |
| `POST …/stories/{sid}/run` | `StoryService.Run(pid, sid string, req RunRequest) (string, error)`（异步，返回 runID） |
| `POST …/panels/{pid}/regenerate` | `StoryService.RegeneratePanel(pid, sid, panelID string, opt RegenOpt) error`<br>`RegenOpt{PromptOverride string, Seed *int64, Persist bool}` —— `Persist=false` 即「仅本次生效」，不写回故事板 |
| —（新增） | `StoryService.RegeneratePanels(pid, sid string, panelIDs []string, opt RegenOpt) error`（批量重绘） |
| —（新增） | `StoryService.CancelPanel(pid, sid, panelID string) error`（取消在途的单格请求） |
| `POST …/lines/{pid}/{i}/resynth` | `StoryService.ResynthLine(pid, sid, panelID string, idx int) error` |
| —（新增） | `StoryService.Update(pid, sid string, in UpdateStoryIn) (*Story, []string, error)`（基本信息就地保存，返回被置为失效的阶段列表，供前端就地提示） |
| —（新增） | `StoryService.Clone(pid, sid string) (*Story, error)`（复制 storyboard 与参数，不复制产物） |
| —（新增） | `StoryService.Delete(pid, sid string) error`（递归删除故事目录） |
| `PUT …/storyboard` | `StoryService.UpdateStoryboard(pid, sid string, sb Storyboard) (*Story, error)` |
| `GET/POST /api/config` | `ConfigService.Get() ConfigView` / `ConfigService.Save(map[string]any) error` |
| `GET /api/voices` | `VoiceService.List() ([]Voice, error)` |
| `GET …/artifacts?path=` | ArtifactService 的 Route（见 §4.3） |
| —（新增） | `SystemService.PickDirectory(title string) (string, error)` |
| —（新增） | `SystemService.RevealInFolder(path string) error` |
| —（新增） | `SystemService.FfmpegStatus() FfmpegInfo` |
| —（新增） | `ConfigService.TestConnectivity(target string) TestResult` |
| —（新增） | `StoryService.Cancel(pid, sid string) error` |

前端调用：

```ts
import { Run } from '../bindings/huaben-factory/storyservice'
const runId = await Run(pid, sid, { stages: ['all'] })
```

**错误约定**：Go 方法返回的 `error` 会让前端 Promise reject。业务错误统一用
`AppError{Code, Message, Detail}`（实现 `error` 接口），前端按 `Code` 分流 UI
（如 `ARK_KEY_INVALID` → 直接跳设置页）。

**注意**：Service 的**所有导出方法**都会被生成绑定。因此这几个 Service 只放刻意
设计过的前端 API，内部依赖（store、provider、orchestr）一律用非导出字段持有。

### 4.2 事件（替代 SSE）

Go 侧 `app.Event.Emit(name, data)`，前端 `@wailsio/runtime` 的 `Events.On(name, cb)`。

- **主题**：
  - `story:<story_id>` —— 故事级细粒度事件（逐格、逐句、合成进度），**仅在打开该故事的工作台时订阅**；
  - `app:story-status` —— **全局故事状态广播**，任意故事的 status/stage 变化时发出，应用级订阅一次，驱动**侧栏状态点**与列表页徽标。没有它，侧栏无法反映未打开故事的状态：

    ```jsonc
    { "type":"story-status", "projectId":"…", "storyId":"…",
      "status":"images_done", "stage":"audio", "done":8, "total":12 }
    ```
  - `app:ffmpeg` —— 依赖状态变化；`app:toast` —— 全局提示。
- **信封**（字段与旧 SSE 对齐，前端 reducer 逻辑可直接复用）：

```jsonc
{ "type":"stage",   "storyId":"…", "stage":"image", "state":"running" }
{ "type":"panel",   "storyId":"…", "panelId":"p03", "state":"done|failed|skipped",
  "imageUrl":"/artifacts/<pid>/<sid>/panels/p03.png?v=1710000000", "seed":42 }
{ "type":"line",    "storyId":"…", "lineKey":"p02/0", "state":"done",
  "audioUrl":"/artifacts/<pid>/<sid>/audio/narrator_p02_0.wav", "durationS":1.8 }
{ "type":"compose", "storyId":"…", "state":"running", "progress":0.42,
  "videoUrl":"/artifacts/<pid>/<sid>/output/project.mp4" }
{ "type":"error",   "storyId":"…", "code":"RATE_LIMIT", "message":"…", "detail":{} }
{ "type":"story",   "storyId":"…", "state":"done|partial|failed" }
```

前端：

```ts
import { Events } from '@wailsio/runtime'
const off = Events.On(`story:${sid}`, (e) => storyStore.apply(e.data))
onUnmounted(off)   // Events.On 返回解绑函数，切换故事时必须调用，否则事件串台
```

- **幂等**：reducer 按 `panelId` / `lineKey` 覆盖写入，事件重放无副作用；
  进入工作台先 `StoryService.Get()` 拉全量快照，再订阅增量，避免订阅前丢事件。

### 4.3 资源访问（图片 / 音频 / 视频）

v3 的 Service 可以带 `Route` 并实现 `http.Handler`，请求走 `http://wails.localhost/<route>/…`。
这比 v2 自己塞 AssetServer Handler 干净，且天然支持 `http.ServeFile` 的 Range（视频拖进度条）。

```go
type ArtifactService struct{ store *store.Store }

func (a *ArtifactService) ServeHTTP(w http.ResponseWriter, r *http.Request) {
    // /artifacts/<project_id>/<story_id>/<相对路径>
    pid, sid, rel, ok := parseArtifactPath(r.URL.Path)
    if !ok { http.NotFound(w, r); return }

    dir, err := a.store.StoryDir(pid, sid)
    if err != nil { http.NotFound(w, r); return }

    full := filepath.Join(dir, filepath.Clean("/"+rel))
    // ★ 目录穿越防护：Clean 之后必须仍在 dir 内
    if !strings.HasPrefix(full, filepath.Clean(dir)+string(os.PathSeparator)) {
        http.Error(w, "forbidden", http.StatusForbidden); return
    }
    w.Header().Set("Cache-Control", "no-cache")
    http.ServeFile(w, r, full)   // 自带 Range / Last-Modified / Content-Type
}

// 注册：application.NewServiceWithOptions(svc, application.ServiceOptions{Route: "/artifacts"})
```

前端直接 `<img src="/artifacts/p1/s1/panels/p03.png?v=…">`、
`<video src="/artifacts/p1/s1/output/project.mp4">`。
URL 上带 `?v=<updatedAt>` 使单格重生成后强制刷新。

### 4.4 生命周期钩子

v3 的 Service 支持 `ServiceStartup` / `ServiceShutdown`，正好承接旧版 FastAPI 的 lifespan：

| 钩子 | 做什么 |
|---|---|
| `ProjectService.ServiceStartup` | 加载 registry、扫描默认工作区补漏 |
| `StoryService.ServiceStartup` | 把上次异常退出时残留为 `running` 的阶段重置为 `pending`（进程已死，锁已释放） |
| `ConfigService.ServiceStartup` | 读 settings.json + 钥匙串，构造 Provider 工厂 |
| `SystemService.ServiceStartup` | 异步探测 ffmpeg/ffprobe，完成后 `app:ffmpeg` 事件通知前端 |
| `StoryService.ServiceShutdown` | 取消所有在跑的 run，等待 ffmpeg 子进程退出，落盘 story.json |

> 启动顺序 = 注册顺序，关闭顺序相反；`ServiceStartup` 返回 error 会阻止应用启动，
> 所以里面**不要**做网络请求（ffmpeg 探测也放 goroutine 里异步做）。

**退出确认**（FR-1.8）：窗口关闭事件里检查 `Runner.HasRunning()`，有任务在跑则
用 `app.Dialog.Question()` 弹确认框，用户选"取消"就阻止关闭。

## 5. Go 侧详细设计

### 5.1 数据模型（`internal/model`）

字段名与旧版 Python 的 JSON 序列化结果**逐一对齐**（snake_case tag），保证磁盘互通。

```go
type Line struct {
    Speaker    string   `json:"speaker"`               // "narrator" 或角色 id
    Text       string   `json:"text"`
    AudioFile  string   `json:"audio_file,omitempty"`  // 相对故事目录
    DurationS  *float64 `json:"duration_s,omitempty"`
    StartS     *float64 `json:"start_s,omitempty"`
}

type Panel struct {
    PanelID        string   `json:"panel_id"`
    Scene          string   `json:"scene"`
    SceneDescCN    string   `json:"scene_desc_cn,omitempty"`
    VisualPromptEN string   `json:"visual_prompt_en"`
    NegativePrompt string   `json:"negative_prompt,omitempty"`
    Seed           *int64   `json:"seed,omitempty"`
    Lines          []Line   `json:"lines"`
    ImageFile      string   `json:"image_file,omitempty"`
    ImageBackend   string   `json:"image_backend,omitempty"`  // 恒为 "seedream"
    ShowStartS     *float64 `json:"show_start_s,omitempty"`
    ShowDurationS  *float64 `json:"show_duration_s,omitempty"`
}

type Project struct {
    ProjectID   string    `json:"project_id"`
    Name        string    `json:"name"`         // 剧集名
    Description string    `json:"description"`  // 一句话简介：题材与受众
    WorkDir     string    `json:"work_dir"`     // 绑定后不可更改
    CreatedAt   time.Time `json:"created_at"`
    UpdatedAt   time.Time `json:"updated_at"`
}

type Character struct {
    ID           string `json:"id"`
    Name         string `json:"name"`
    AppearanceCN string `json:"appearance_cn"`
    AppearanceEN string `json:"appearance_en"`
    VoiceID      string `json:"voice_id,omitempty"`   // 新：在线音色标识
    VoiceRef     string `json:"voice_ref,omitempty"`  // 旧：本地参考音频，local_http 通道与旧数据兼容
    ImageRef     string `json:"image_ref,omitempty"`  // input/<id>.png 定妆图
}

type Storyboard struct {
    Version         int         `json:"version"`         // 1
    Title           string      `json:"title"`
    DurationTargetS int         `json:"duration_target_s"`
    AspectRatio     string      `json:"aspect_ratio"`    // "16:9" | "9:16"
    Style           string      `json:"style"`           // "whiteboard_bw" | "whiteboard_color"
    Characters      []Character `json:"characters"`
    Panels          []Panel     `json:"panels"`
}

type StageState string  // pending running done failed skipped
type StoryStatus string // draft storyboard_ready images_done audio_done
                        // timing_ready compositing done partial failed

type Story struct {
    ProjectID string                `json:"project_id"`
    StoryID   string                `json:"story_id"`
    Title     string                `json:"title"`
    Episode   int                   `json:"episode,omitempty"`   // 话次：剧集内序位，缺省时按创建时间取序号
    Topic     string                `json:"topic,omitempty"`
    Script    string                `json:"script,omitempty"`
    Status    StoryStatus           `json:"status"`
    Stages    map[string]StageState `json:"stages"`
    Storyboard *Storyboard          `json:"storyboard,omitempty"`
    Error     string                `json:"error,omitempty"`
    CreatedAt time.Time             `json:"created_at"`
    UpdatedAt time.Time             `json:"updated_at"`
}
```

### 5.2 存储（`internal/store`）

- **应用数据根目录**：固定为 `~/.huaben-factory/`（`os.UserHomeDir()` + `.huaben-factory`），**macOS 与 Windows 使用同一路径形态**，不走 `os.UserConfigDir()`。
  - 取舍：牺牲了 macOS 的 `Application Support` 惯例，换来跨平台单一路径、用户可直接 `cd` 进去排查、备份与迁移只需拷一个目录。
  - Windows 上点号前缀**不会**自动隐藏（Windows 用文件属性而非命名约定），首次创建后需调用 `syscall.SetFileAttributes` 打上 `FILE_ATTRIBUTE_HIDDEN`。
  - 该路径不提供设置项；确需迁移由用户手工移动目录（应用启动时若目录不存在则重建为空）。
- **registry.json**：`{"projects":[{"project_id":"…","work_dir":"…"}]}`，位于 `~/.huaben-factory/registry.json`。自定义 work_dir 的项目靠它被发现。
- **项目摘要缓存（`project.json` 内的 `stories[]`）**：列表页、侧栏树与剧集统计所需的数字全部来自这里，**任何列表场景都不得读 `story.json`**。

```go
type StorySummary struct {
    StoryID    string      `json:"story_id"`
    Title      string      `json:"title"`
    Episode    int         `json:"episode"`
    Status     StoryStatus `json:"status"`
    PanelCount int         `json:"panel_count"`
    HasOutput  bool        `json:"has_output"`   // output/project.mp4 是否存在
    UpdatedAt  time.Time   `json:"updated_at"`
}
// Project.Stories []StorySummary `json:"stories"`
```

  - **为什么需要**：`story.json` 内嵌完整 storyboard，单个可达数十 KB。若列表页要显示「故事 6 · 成片 1 · 待修复 1」就得读遍所有故事，10 项目 × 20 故事 = 200 次解析，冷启动 ≤2s 的 NFR 会被打穿。
  - **维护时机**：创建/重命名/删除故事、阶段状态迁移、合成完成——均在同一次事务内更新摘要并原子落盘。
  - **自愈**：摘要缺失、条目数与 `stories/` 实际子目录数不符、或 `project.json` 解析失败时，扫描目录重建摘要并记一条 warn 日志。**摘要是缓存不是权威**，权威始终是 `story.json`。
  - **项目级聚合**（故事数 / 成片数 / 运行中 / 待修复）由摘要数组现算，不额外落盘，避免二次不一致。
  - **启动路径**：只读 `registry.json` + 每个 `project.json`（N 个小文件），不碰任何 `story.json`；进入某个故事的工作台时才加载它的 `story.json`。

- **原子写**：所有 JSON 落盘走 `writeAtomic(path, data)` = 写同目录临时文件 → `f.Sync()` → `os.Rename`。Windows 上 `os.Rename` 覆盖已存在文件是允许的（Go 内部用 `MoveFileEx`），无需特判。
- **写合并**：`story.json` 在逐格/逐句进度中会高频更新 → `StoryStore` 内做 200ms 防抖批量落盘，终态与阶段切换时强制立即落盘。
- **并发**：每个 story 一把 `sync.Mutex`（`map[storyID]*sync.Mutex`），保证读改写不丢更新。
- **删除语义**（沿用旧版）：自定义 work_dir 的项目只删 `project.json` 与 `stories/`，不动用户目录里的其它文件；默认工作区项目整目录删除。
- **缓存 `cache.go`**：内容寻址，产物存 `~/.huaben-factory/cache/{image,audio}/<sha1前2位>/<sha1>.<ext>`，命中后**硬链接优先、失败回退复制**到故事目录（省磁盘）。
  - 图像 key：`sha1(model | prompt | negative | width | height | seed | refImagesSHA)`
  - 音频 key：`sha1(engine | voiceID | text | speed | volume | pitch)`
  - 命中 → 该项阶段状态记 `skipped`，不发起请求。

### 5.2b 项目与故事的 CRUD 语义

项目 = 剧集（一级），故事 = 剧集中的一话（二级）。两级的增删改各有约束，实现时不得放宽：

| 操作 | 约束 |
|---|---|
| 新建项目 | 名称必填；简介选填；`work_dir` 预填默认值 `~/.huaben-factory/projects/<id>/`，可点「自定义」改到任意位置。创建即写 `registry.json` |
| 编辑项目 | **仅 `name` 与 `description` 可改**。`work_dir` 一经绑定即锁定——既有 `stories/` 全部以它为根，改路径会让历史产物整体失联。UI 该字段只读并标注「已锁定」；需要迁移则引导新建项目 |
| 删除项目 | 需用户输入项目名**完全匹配**方可提交。自定义 `work_dir`：仅解除 registry 登记并删除本应用产生的 `project.json` 与 `stories/`，目录内其它用户文件不动；默认工作区项目：整目录删除。不提供撤销 |
| 新建故事 | 归属项目在创建时确定，之后不可更改。`episode` 取当前项目内最大话次 +1 |
| 编辑故事 | 表单与新建一致，但**必须就地提示下游失效范围**（见下表），不得静默失效 |
| 克隆故事 | 复制 storyboard 与参数，**不复制产物**（panels/audio/output），新故事状态回到 `draft` |
| 删除故事 | 递归删除 `<work_dir>/stories/<sid>/`；同项目其它故事不受影响 |
| 跨项目转移故事 | **不支持**。故事目录物理隶属所属项目的 `work_dir`，跨项目意味着跨磁盘搬运整棵目录树并重写 registry；本版以「克隆为新故事」替代 |

**编辑故事的下游失效矩阵**（`StoryService.UpdateStory` 依此把相应阶段置回 `pending`）：

| 改动字段 | 失效范围 |
|---|---|
| `title` / `description` | 无 |
| `topic` / `script`（内容来源） | `storyboard` 起全部失效 |
| `duration_target_s` | 同上；已出图分镜标记为待重算 |
| `aspect_ratio`（画幅） | `image` 起失效——既有分镜尺寸不符，必须重新出图 |
| `style`（画风） | `image` 起失效 |
| 角色 `voice_id` | 仅 `audio` 及其下游；已生成音频需用户手动重录，不自动作废 |

### 5.3 编排（`internal/orchestr`）

```go
type RunRequest struct {
    Stages []string `json:"stages"`  // ["all"] 或 ["storyboard","image",...]
    Panels []string `json:"panels"`  // 仅重跑这些格
    Lines  []string `json:"lines"`   // "p02/0" 形式
    Force  bool     `json:"force"`   // 忽略缓存
}
```

阶段依赖：

```
storyboard ─┬─▶ image ─┐
            └─▶ audio ─┴─▶ timing ─▶ compose ─▶ done
```

规则：

1. 每个阶段执行前检查产物是否齐备且缓存有效 → 是则记 `skipped` 直接过；
2. `image` 与 `audio` 用同一个 `errgroup` 并行启动，各自内部再按 `panel` / `line` fan-out，受各自闸门限流；
3. **失败不快速退出**：`errgroup.WithContext` 会在首个错误时取消同组任务，这不符合"单点失败不中断"的需求 → 逐项错误收集进 `[]ItemError`，goroutine 内部**不返回 error**，阶段结束后统一判定：全成功 → `done`；部分失败 → 阶段 `failed`，故事 `partial`，继续走后续阶段（timing/compose 仅在有可用素材时才跑）；
4. **下游失效**：任何 panel 图或 line 音频被重新生成后，`timing` 与 `compose` 阶段自动置回 `pending`，前端显示"待重新合成"；
5. 断点续跑：`Runner.Resume(storyID)` 从首个非 `done` 阶段重入；启动时扫描 registry，把处于 `running` 的故事重置为 `pending`（进程已死，锁已释放）。

### 5.3b 运行入口与步骤可达性（对应 PRD FR-8.3b/c）

**执行入口只有顶栏两个，作用域显式**：

| 按钮 | 语义 | 对应调用 |
|---|---|---|
| `运行到本步` | 从首个未完成阶段跑到当前步 | `Run({stages: 首个未完成 … 当前步})` |
| `运行到成片` | 从首个未完成阶段一路跑到 compose | `Run({stages:["all"]})` |
| `终止`（运行中替换上述两个） | 取消当前 run | `Cancel(pid, sid)` |
| `重新合成`（第⑤步专用） | 只跑 compose | `Run({stages:["compose"], force:true})` |

底栏不承载执行：只放本步产物导出与 `下一步 ›` 导航；第①步的 `保存` 仅调 `UpdateStoryboard`，不触发运行。

**步骤可达性**由阶段依赖推导，前端不得自行判断：

```
storyboard ─┬─▶ image ─┐
            └─▶ audio ─┴─▶ timing ─▶ compose
```

`StoryService.Get()` 返回的 `stages` 即可推出：某步就绪 ⟺ 其全部前置阶段为 `done`/`skipped`。
未就绪步骤在 UI 上禁用并说明原因（如「④⑤ 需画面与语音均完成」）。

**运行中锁定**：`stages` 中存在 `running` 时，故事板编辑器与基本信息表单置为只读，避免产物与故事板不一致。

**带缺口继续**：`image` 阶段有失败项时点「下一步」，前端弹确认；用户确认后 `Run({stages:["timing","compose"]})`，缺图的分镜以占位画面参与合成，故事置 `partial`。

### 5.4 编剧服务（M2 · `pipeline/storyboard.go` + `provider/text/deepseek.go`）

- **调用**：DeepSeek 的 OpenAI 兼容 `/chat/completions`，`response_format={"type":"json_object"}`，模型默认 `deepseek-v4-flash`。用标准库 `net/http` 即可，不引入 OpenAI SDK。
- **System Prompt**（`internal/prompt`，与旧版一致）：

```
你是白板手绘漫画的分镜编剧。输出严格符合给定 JSON schema 的 storyboard。
1. 中文叙事，总字数按目标时长：约 4–5 字/秒（含句间停顿）。
2. 每格 visual_prompt_en 必须以 STYLE_ANCHOR 开头。
3. 画面内禁止出现文字，提示词一律附加 "no text, no words, no letters, no watermark"。
4. 凡出场角色，其 appearance_en 必须逐字复用 characters[].appearance_en。
5. 每格 lines ≤ 3 句，单句 ≤ 40 字；数字用中文读法（"2025年"→"二零二五年"）。
6. 总格数 = ceil(duration_target_s / 6)，每格 5–7s。
```

- **STYLE_ANCHOR**
  - 黑白档：`whiteboard doodle comic strip, black ink hand-drawn sketch on plain white background, thin outline, simple cartoon shapes, no shading, no color, clean minimal board illustration`
  - 淡彩档：黑白档 + `with sparse light pastel accents (single accent color per panel)`
- **校验与自愈**（三层）：
  1. `json.Unmarshal` 到 `Storyboard`；
  2. 规则校验器：`panel_id` 唯一、每个 `speaker` 在角色表内、`visual_prompt_en` 含 `no text`、`appearance_en` 复用一致、字数/时长偏差在 ±30% 内；
  3. 失败 → 把错误清单拼回对话重试（≤2 次）；仍失败 → 故事 `failed`，**保留模型原始输出**供前端展示与手动编辑。

### 5.5 画面服务（M3 · `pipeline/image.go` + `provider/image/seedream.go`）

**服务层策略**

1. 无角色格 → 纯文生图；
2. 含角色格 → 先确保定妆图存在：首见角色用 `appearance_en` 生成半身定妆图存 `input/<char_id>.png`，后续含该角色的格把定妆图作为参考图上送 **[待复核：3.0 t2i 的参考图/图生图字段与能力]**；能力不足时降级为"强文字约束 + 固定 seed"，并在 UI 标注一致性局限；
3. 尺寸：按 `aspect_ratio` 换算（16:9 → 1280×720 档，9:16 转置），一次生成到位；
4. seed：未指定则随机生成并**回写 storyboard**（可复现）；同参数重试用同 seed，连续失败则换 seed，上限 3 次；

**Provider 实现要点**

- 端点 `POST {SEEDREAM_BASE_URL}{SEEDREAM_IMAGE_PATH}`，鉴权 `Authorization: Bearer <ARK_API_KEY>`；
- 请求体 `{model, prompt, size, response_format, seed, watermark}` **[待复核：size 取值形态、seed/negative_prompt/watermark 是否受支持]**；
- 响应可能是 `b64_json` 或 `url`：**URL 型必须立即下载落盘**（官方链接约 24h 过期）；
- 重试矩阵：

| 状况 | 处理 |
|---|---|
| 429 | 指数退避排队重试（1s→2s→4s，上限 5 次），并广播"限流中"事件 |
| 5xx / 网络超时 | 指数退避重试，上限 3 次 |
| 401 / 403 | 不重试，抛 `ARK_KEY_INVALID`，前端引导到设置页 |
| 内容审核拒绝 | 不重试，抛 `CONTENT_REJECTED` 并回显被拒提示词，引导用户改写 |

- 客户端超时：单次请求 120s（`http.Client.Timeout` + `context`）。
- **无单格百分比进度**：`/images/generations` 是同步接口，响应原子——要么未返回，要么整图返回，**中间没有任何进度可读**。因此：
  - 单格 UI 只有三种在途态：`请求中`（不确定态动画）、`排队中 · 第 N 次重试`（命中 429 退避时）、`失败`；**不得渲染百分比**；
  - 整体进度用「已完成 N / 总数 M」，这是真实可得的；
  - 若后续方舟提供异步任务提交 + 轮询查询接口，再回退到真实百分比。

### 5.6 配音服务（M4 · `pipeline/speech.go` + `provider/tts/*`）

**预处理（与引擎无关，`internal/prompt/textnorm.go`）**

1. 数字规整：`2025年` → `二零二五年`；`3.5` → `三点五`；百分号、温度、货币符号口语化；
2. 长句切分：按 `，。！？；：` 切为 ≤40 字片段；
3. 空白与特殊符号清洗（emoji、Markdown 残留）。

**音色绑定**：角色用 `Character.VoiceID`；未绑定（含 `narrator`）时退回配置的默认音色。
**说话人标识不是音色标识**——`narrator` 与角色 id 都不是合法音色 ID，绝不可直接下发给
Provider，否则服务端会因音色不存在而拒绝整句。默认语速同样取自配置，由 `Providers`
携带进编排层，使编排层不依赖 config，也让设置页保存后的热替换一并生效。

#### 5.6.0 默认后端：豆包语音单向流式 HTTP（`provider/tts/openspeech.go`）

**形态 C**（PRD 决策 D3b）。协议见 docs.volcengine.com/docs/6561/2528925。

| 项 | 值 |
|---|---|
| 协议 | HTTP Chunked，响应是**按行分隔的 JSON** |
| 地址 | `POST https://openspeech.bytedance.com/api/v3/tts/unidirectional` |
| 鉴权 | `X-Api-Key`（豆包语音控制台「API Key 管理」签发，**一把即可**） |
| 模型 | `X-Api-Resource-Id`：`seed-tts-2.0`（预置音色）/ `seed-icl-2.0`（复刻音色） |
| 请求 | `{"req_params":{"text","speaker","audio_params":{"format","sample_rate","speech_rate"}}}` |
| 响应 | 每行 `{"code","message","data"}`：`code=0` 且 `data` 非空为 base64 音频分片；`code=20000000` 表示流结束；其余 `code>0` 为错误 |
| 语速 | `speech_rate` ∈ [-50,100]，100 = 2 倍速、-50 = 0.5 倍速；上层的倍速按 `(speed-1)*100` 换算 |
| 时间戳 | `enable_subtitle` 可返回**字级时间戳**（当前未启用，字幕对齐仍用 ffprobe 实测，见 §5.7） |

实现要点：

- **行缓冲要调大**。单个 base64 分片可达数百 KB，`bufio.Scanner` 默认 64KB 会截断整次合成。
- **先看 `data` 再看 `code`**。结束帧也可能带最后一段音频，先判 `code==20000000` 就 break 会丢尾音。
- **探针用空文本**。参数校验在合成之前，因此不计费；参数被拒即说明鉴权已通过（与 Seedream 探针同一思路，§5.10.1）。

#### 5.6.1 可选后端：边缘大模型网关 Realtime（`provider/tts/ark.go`）

**形态 B**（PRD 决策 D3b）。凭据为 `ARK_GATEWAY_KEY`，**独立于生图用的 `ARK_API_KEY`**——
该网关只认自己控制台签发的访问密钥，且须在密钥上绑定 Doubao-语音合成模型；
拿方舟 API Key 打过去返回 `401 / 30070102 The API Key is invalid`（2026-09-04 实测，PRD R4b）。

| 项 | 值 |
|---|---|
| 协议 | WebSocket（事件驱动，OpenAI Realtime 风格） |
| 地址 | `wss://ai-gateway.vei.volces.com/v1/realtime?model=doubao-tts` |
| 鉴权 | `Authorization: Bearer $ARK_GATEWAY_KEY`（边缘大模型网关控制台签发，需绑定 doubao-tts 模型） |
| 音色 | 预置音色 ID（如 `zh_female_kailangjiejie_moon_bigtts`）或声音复刻得到的自定义音色 ID |
| 时间戳 | **不提供**字级/句级时间戳 → 字幕对齐固定用 ffprobe 实测（§5.7） |

**事件流**：

```
连接建立
  ├─▶ tts_session.update   { voice, output_audio_format, output_audio_sample_rate,
  │                          text_to_speech.model }        # 连接后发一次
  ◀── tts_session.updated                                  # 服务端确认
  │
  ├─▶ input_text.append    { delta: "第一句文本" }          # 可多次分片追加
  ├─▶ input_text.done                                       # 该句文本发完
  ◀── response.audio.delta { delta: "<base64 音频分片>" }    # 多次
  ◀── response.audio.done                                   # ★ 该句合成结束
  │
  ├─▶ input_text.append / input_text.done   ← 下一句，复用同一条连接
  …
```

**关键设计点**：

1. **连接复用（FR-4.1b）**：一条连接可顺序合成多句。`ArkRealtimeProvider` 内部维护一个
   `session`，一次 run 建一条连接跑完全部台词，避免 20 句 = 20 次握手；
2. **顺序性**：一条连接同刻只能有一句在合成（append→done→delta*→done 是串行的）。
   因此 `ttsGate` 的并发度 = **打开的连接数**，不是单连接内的并发。默认 2 → 开 2 条连接，
   台词按轮询分发；
3. **接口收敛**：上层 `pipeline/speech.go` 看到的仍是一次 `Synthesize(ctx, req) (*SpeechResult, error)`；
   WebSocket 的会话管理、分片拼接、超时全部封在 provider 内部；
4. **分片拼接**：`response.audio.delta` 的 `delta` 是 base64，逐片解码追加到 buffer，
   收到 `response.audio.done` 才算一句完成，然后落盘；
5. **超时与重连（FR-4.1c）**：单句设合成超时（默认 60s）；连接断开或超时 → 关掉重建，
   从该句重合成（已完成的句子不受影响，缓存也不会失效）；连续失败 3 次降级为"逐句重建连接"模式；
6. **取消**：run 的 context 取消时关闭连接，正在等待的句子返回 `CANCELED`；
7. **Go 侧 WebSocket 库**：`github.com/coder/websocket`（原 nhooyr.io/websocket，API 简洁、
   原生 context 支持）；`gorilla/websocket` 亦可。

```go
type ArkRealtimeProvider struct {
    apiKey  string
    voice   string
    format  string   // mp3 | pcm | ogg_opus
    sampleR int
    pool    *sessionPool   // 复用连接，大小 = ttsGate 并发度
}

func (p *ArkRealtimeProvider) Synthesize(ctx context.Context, req SpeechRequest) (*SpeechResult, error) {
    s, err := p.pool.acquire(ctx, req.VoiceID)   // 取一条已 tts_session.update 过的连接
    if err != nil { return nil, err }
    defer p.pool.release(s)

    if err := s.send(ctx, event{Type: "input_text.append", Delta: req.Text}); err != nil { return nil, err }
    if err := s.send(ctx, event{Type: "input_text.done"}); err != nil { return nil, err }

    var buf bytes.Buffer
    for {
        ev, err := s.recv(ctx)                    // 受单句超时约束
        if err != nil { return nil, err }
        switch ev.Type {
        case "response.audio.delta":
            b, _ := base64.StdEncoding.DecodeString(ev.Delta)
            buf.Write(b)
        case "response.audio.done":
            return p.persist(req, buf.Bytes())    // 落盘 + ffprobe 测时长
        case "error":
            return nil, mapArkError(ev)
        }
    }
}
```

> **音色切换**：`voice` 是在 `tts_session.update` 里设的会话级配置。不同角色音色不同 →
> 要么按音色分池（同音色的句子走同一条连接），要么在切音色时重发 `tts_session.update`。
> 实现取 **按音色分池**：角色数 ≤4，池子很小，且避免了会话状态来回切换的不确定性。

#### 5.6.2 备选后端：openspeech V3 HTTP（`provider/tts/openspeech_v3.go`，P1）

形态 C，纯 HTTP，无 WebSocket 复杂度，作为形态 B 出问题时的同接口替换：

- `POST https://openspeech.bytedance.com/api/v3/tts/unidirectional`
- Header 鉴权：`X-Api-App-Id` / `X-Api-Access-Key` / `X-Api-Resource-Id`
- 凭据与 Ark API Key **不同**，需用户在豆包语音控制台另取；因此配置页该后端下才显示这三个字段
- 官方对大模型音色推荐 V3 接口 **[待复核：请求体字段与返回结构]**

#### 5.6.3 本地 HTTP 后端（`provider/tts/localhttp.go`，P1）

对接用户自建的 CosyVoice/F5-TTS 服务，约定契约：

```
POST {base_url}/tts
{ "text":"…", "voice_ref":"/abs/path.wav", "voice_ref_text":"…", "speed":1.0 }
→ 200 audio/wav（二进制）或 { "audio_base64":"…", "sample_rate":24000 }
```

#### 5.6.4 公共后处理

- 落盘 `audio/<speaker>_<panel>_<idx>.wav`（mp3 先转 wav 24kHz mono）；
- 用 `ffprobe` 读**实际时长**（不信任估算），回填 `line.duration_s`；
- 缓存键：`sha1(engine | voiceID | text | speed | format | sampleRate)`。

### 5.7 时间轴（M5 · `pipeline/timing.go`）

**逐行移植旧实现**，常量保持一致：`LEAD_S=0.3`（片头留白）、`GAP_S=0.35`（格间缓冲）。

```go
func BuildTimeline(sb *Storyboard) float64 {
    cursor := LeadS
    for i := range sb.Panels {
        p := &sb.Panels[i]
        p.ShowStartS = ptr(cursor)
        for j := range p.Lines {
            p.Lines[j].StartS = ptr(cursor)
            cursor += deref(p.Lines[j].DurationS, 1.0)
        }
        innerEnd := cursor
        p.ShowDurationS = ptr(innerEnd - *p.ShowStartS + GapS)
        cursor = innerEnd + GapS
    }
    return cursor  // 总时长
}
```

产物：
- `subtitle.srt`：`HH:MM:SS,mmm` 格式，角色行前缀 `角色名：`（可配）；
- `captions.json`：`[{text,startMs,endMs,timestampMs,confidence}]`（保留旧格式，便于外部工具与将来重新引入 Remotion）。

**时长来源**：`ffprobe -v error -show_entries format=duration -of csv=p=0 <file>`。若服务商返回了权威时长/时间戳，优先采用（P2）。

### 5.8 合成（M6 · `pipeline/compose.go` + `provider/composer/ffmpeg.go` + `internal/render`）

#### 5.8.1 字幕位图渲染（不依赖 libass / drawtext）

系统 ffmpeg 的编译选项不可控（`--enable-libass`、`--enable-libfreetype` 未必开启），因此**字幕在 Go 侧画成 PNG**：

- 库：`github.com/fogleman/gg`（内部 freetype）；
- 字体：`//go:embed assets/fonts/…` 内嵌一份中文字体（建议对常用汉字做子集化，把体积压到 3–5MB）；找不到内嵌字体时回退系统字体（macOS PingFang、Windows 微软雅黑）；
- 每个字幕片段渲染一张 **仅字幕条大小**（`W × 220`）的 RGBA PNG，而非整帧——省内存、省 CPU；
- 样式：居中、白色填充 + 黑色描边（描边靠同字符多次偏移绘制实现）、可选半透明底色条；按标点自动折行，单行 ≤18 字，最多 2 行。

#### 5.8.2 单遍 ffmpeg 合成（替代旧版"逐段编码 + concat"）

旧实现把每个字幕子段渲染成整帧 PNG，各编一段 `.ts` 再 concat——磁盘与时间开销大。新方案**一次 filter_complex 出片**：

```
输入：
  -loop 1 -t <dur_i> -i panels/p01.png       # 每格一个
  -loop 1        -i tmp/sub_j.png            # 每条字幕一个（不设 -t，由 enable 控制）
  -i audio/xxx.wav                           # 每句一个

视频链：
  [i:v] scale=W:H:force_original_aspect_ratio=decrease,
        pad=W:H:(ow-iw)/2:(oh-ih)/2:white, setsar=1, fps=FPS,
        fade=t=in:st=0:d=0.2, fade=t=out:st=<dur_i-0.2>:d=0.2 [v_i]
  [v_0][v_1]…concat=n=N:v=1:a=0 [base]
  [base][s_0] overlay=x=0:y=H-260:enable='between(t,a0,b0)' [o_0]
  [o_0][s_1] overlay=…:enable='between(t,a1,b1)' [o_1]  …  → [vout]

音频链：
  [k:a] adelay=<start_ms>|<start_ms> [a_k]
  [a_0][a_1]…amix=inputs=M:normalize=0:dropout_transition=0 [mix]
  [mix] apad [aout]

输出：
  -map [vout] -map [aout] -t <total>
  -c:v libx264 -preset medium -crf 20 -pix_fmt yuv420p -r FPS
  -c:a aac -b:a 192k -movflags +faststart output/project.mp4
```

要点与坑：

- **不能用 `-shortest`**：混音轨常比画面短，会把成片截断（旧版踩过）；用 `-t <total>` + 音频 `apad` 补静音；
- `amix` 必须 `normalize=0`（否则句子少时整体音量被抬高）、`dropout_transition=0`（否则一句讲完音量跳变）；
- 字幕输入用无限 `-loop 1`（不加 `-t`），显示区间完全交给 `enable='between(t,a,b)'`，避免输入提前 EOF 后 overlay 把最后一帧粘住；
- `pad` 用白色，契合白板画风；
- 入场动效（FR-6.4，P1）：在 `[v_i]` 链上加 `zoompan=z='min(zoom+0.0004,1.06)':d=<frames>:s=WxH:fps=FPS`，需实测确认不引入抖动；不达标就退回纯静帧 + 淡入淡出。

#### 5.8.3 编码器能力检测与回退

`ffmpeg -hide_banner -encoders` 一次性缓存结果，按优先级挑选：

```
libx264  →  h264_videotoolbox (macOS 硬编)  →  openh264  →  mpeg4（最后兜底，画质差，UI 提示）
音频：aac  →  libmp3lame（容器改 mp4 仍可 aac，缺失才降级）
```

#### 5.8.4 进度与取消

- 进度：`-progress pipe:1 -nostats`，解析 `out_time_ms=` / `progress=end`，除以总时长得百分比 → `compose` 事件（节流 500ms 一次）；
- 取消：`exec.CommandContext`；Windows 上子进程需按进程组终止（`CREATE_NEW_PROCESS_GROUP` + `taskkill /T /F`），否则 ffmpeg 会残留；取消后清理 `tmp/` 与半成品 mp4。

### 5.9 ffmpeg 探测（`internal/ffbin`）

```go
type FfmpegInfo struct {
    Found      bool     // ffmpeg 与 ffprobe 都可用才为 true
    FfmpegPath string
    FfprobePath string
    Version    string
    Encoders   []string
    Source     string   // "path" | "configured" | "wellknown"
    Hint       string   // 缺失时给前端展示的安装引导
}
```

查找顺序：

1. 用户在设置页手动指定的路径；
2. `exec.LookPath("ffmpeg")`；
3. **平台常见目录**（关键：macOS 上从 Finder 启动的 GUI 进程**不继承 shell 的 PATH**，Homebrew 装的 ffmpeg 单靠 `LookPath` 找不到）：
   - macOS：`/opt/homebrew/bin`、`/usr/local/bin`、`/opt/local/bin`
   - Windows：`C:\ffmpeg\bin`、`%LOCALAPPDATA%\Microsoft\WinGet\Links`、`%ProgramFiles%\ffmpeg\bin`、Chocolatey 的 `C:\ProgramData\chocolatey\bin`
4. 都没有 → `Found=false`，前端在第⑤步与设置页展示引导卡片（可一键复制 `brew install ffmpeg` / `winget install Gyan.FFmpeg`，并提供"手动选择可执行文件"按钮）。

结果缓存在内存，设置页可"重新检测"。

### 5.10 配置与密钥（`internal/config`）

- **非密钥配置** → `~/.huaben-factory/settings.json`；字段元数据（label/type/options/help/show_when）在 Go 侧定义，`GetConfig()` 一并返回给前端**动态渲染表单**（沿用旧版 `CONFIG_FIELDS` 的思路，避免前后端两处维护表单）。
- **密钥** → 系统钥匙串：`github.com/zalando/go-keyring`（macOS Keychain / Windows Credential Manager）。不可用时降级为 `~/.huaben-factory/secrets.json`（权限 0600）并在 UI 标注"当前以文件方式存储"。
- **回显**：只返回掩码（`sk-a****f19a`）；提交空字符串 = 保持原值；单独的"清除"动作才删除。
- **优先级**：settings.json > 环境变量（便于开发调试）> 代码默认值。
- **只落盘非默认项**：settings.json 记录的是**用户改过什么**，而非某一刻的默认值快照。
  全量落盘会让首次保存就把当时的全部默认值冻结进文件，此后再调整代码里的默认值，
  对既有安装完全无效（Load 时文件永远压过新默认）。代价是：用户特意设成与当前默认
  相同的值，日后默认变了该项也跟着变——这个取舍与主流编辑器的 settings.json 一致。
- **音色按引擎分键**：`openspeech_voice` 与 `ark_tts_voice`。两家的音色 ID 空间互不通用，
  共用一个键会在切换引擎后留下一个必然失败的 ID。UI 上仍只呈现一个「默认音色」字段，
  由 showWhen 决定显示哪一个。
- **生效**：保存后由 `ConfigService.Save()` 调 `orchestr.BuildProviders()` 重新装配整组 Provider，再经 `Runner.SetProviders()` 原子替换（`atomic.Pointer[Providers]`），无需重启。
  **例外**：并发闸（`Gates`）的容量由 channel 容量决定，运行中的 goroutine 持有旧 channel，中途替换会让实际并发漂移，故并发相关设置**改动后需重启生效**，设置页对该组字段注明。
- **测试隔离**：系统钥匙串是**机器全局**命名空间，不随数据目录变化——仅把根目录指向 `t.TempDir()` 并不能隔离密钥，测试跑一次就会把用户真实凭据覆盖成测试值。因此 `store.NewPathsAt()`（仅测试使用）标记 `isolated`，`config.NewSecrets()` 据此强制走临时目录下的文件，绝不触碰钥匙串；`TestSecrets_测试环境不得触碰系统钥匙串` 钉住该行为。

#### 5.10.1 连通性自检（`ConfigService.Test`）

设置页每组配置旁提供"检测"按钮。探针由各 Provider 自行实现（可选接口 `Probe(ctx) error`），
原则是**不产生计费**，且能把不同故障区分开——只报"失败"会让用户在四五个可能原因之间盲试：

| 通道 | 探针 | 判据 |
|---|---|---|
| 文本 | `GET {base}/models`（只读，不耗 token） | 401/403 → 凭据无效；其他 4xx/5xx → 网络或服务异常 |
| 图像 | `POST /images/generations`，故意传 `size="0x0"` | **400 = 通过**（参数校验器已开始工作，说明鉴权与模型都对）；401/403 → 凭据无效；404 → 模型名不存在或无权访问 |
| 语音 | 建连 + `tts_session.update` 后立即断开，不发文本 | 401/403 → 需网关访问密钥（报错点名"方舟 API Key 在此网关无效"）；连不上 → 网络 |
| 合成 | 装配期已校验 ffmpeg 与中文字体 | 能构造出 `FFmpeg` 即可用 |

图像探针刻意选一个**必被参数校验拒绝**的请求：Seedream 没有只读端点，正常出图一次要十几秒且按张计费，
而 `0x0` 在鉴权与模型解析之后、真正出图之前就被拒，因此既免费又能穿透到足够深的校验层。

缺凭据不是错误：`BuildProviders` 让对应通道退回 `nil`，并在 `Ready.Warnings` 里给出一条可照做的提示，
前端据此把相应步骤置灰。用户只配一半凭据也能先跑剧本（FR-8.10b 的降级要求）。

配置分组（对应设置页 Tab）：

| 组 | 字段 |
|---|---|
| 文本 | `text_backend`、`deepseek_api_key`、`deepseek_model`、`deepseek_base_url`、`deepseek_timeout_s` |
| 图像 | `image_backend`(seedream/fake)、`ark_api_key`、`seedream_model`、`seedream_base_url`、`seedream_image_path`、`panel_width`、`panel_height` |
| 语音 | `tts_engine`(`ark_realtime` 默认 / `fake`)、`ark_gateway_key`、`tts_voice`、`ark_tts_base_url`、`ark_tts_model`、`tts_speed`；**`ark_gateway_key` 与「图像」组的 `ark_api_key` 是两套凭据，不可互换**。`openspeech_v3`(形态 C) 与 `local_http` 的协议尚未实测落地，故暂不出现在引擎选项中——UI 不列出未实现的选项 |
| 合成 | `ffmpeg_path`、`burn_subtitles`、`render_fps`、`video_width`、`video_height`、`subtitle_font_size`、`subtitle_bottom_margin`、`enable_motion` |
| 资源 | `image_api_concurrency`、`tts_concurrency`、`budget_warn_cny` |

#### 5.10.2 错误码要指对方向

同一个 HTTP 状态码常常对应多种成因，按状态码笼统归类会把人引向错误的排查方向。
实机排查中撞到三次，均已按服务端给的业务码细分：

| 现象 | 笼统归类会说 | 实际成因 | 现在的报法 |
|---|---|---|---|
| 方舟生图 403 | 凭据无效 | `AccountOverdueError` 账户欠费 | `ACCOUNT_OVERDUE`：凭据有效，充值即可恢复 |
| 豆包语音 403 | 密钥错误 | `45000030` 该 Key 未获授权用此资源 | 提示去控制台开通并为该 Key 勾选资源 |
| 豆包语音 45002001 | 鉴权失败（45 段） | 文本为空，属参数类 | `INVALID_INPUT`；探针据此判定鉴权已通过 |

原则：**先取服务端的业务码，取不到再退回 HTTP 状态码**；报错里带上服务端原文，
排查时不必再复现一次请求。

#### 5.10.3 事件载荷：声明了就必须填

事件结构里预留字段却不填，比字段不存在更隐蔽——类型检查过得去、编译没问题，
只有运行时表现异常。实机撞到过一次，排查后发现是三处同一种漏：

| 字段 | 漏填的后果 |
|---|---|
| `PanelEvent.ImageURL` | 故事板要到整步收尾才落盘回传，画完的格子只能等全部画完才显示 |
| `LineEvent.AudioURL` | 同上，合成完的句子要等整步跑完才试听得了 |
| `ComposeEvent.VideoURL` | 成片路径拿不到，调用方只能自己另拼一份，两处必然漂移 |
| `PanelEvent.Attempt` | 限流退避可能等十几秒，界面只显示「绘制中」，分不清等待与卡死 |

约定：**凡在事件里声明了产物路径或进度类字段，就必须在对应时机填上**；
路径一律取 Provider 实际写出的值，不在调用方另拼。
`TestRun_产物事件必须带路径` 一次性守住三条通道。

配套地，测试里的 recorder 留存原始事件而非只计数——「事件发了但字段是空的」
这类问题，统计次数是测不出来的。

#### 5.8.1 首帧封面与片头黑场

合成后额外抽一张首帧存为 `output/poster.jpg`，作为播放器的 `poster`。
`<video>` 在播放前是否绘制首帧，WKWebView 与 WebView2 各行其是，常常只是一块黑；
自备封面比让平台各自决定要稳。抽帧失败不算合成失败——成片已经在了。
早于该功能合成的成片没有封面，播放器改以轻推播放头（`currentTime = 0.001`）
逼它解出一帧兜底。

与之相关，时间轴有**一处对旧实现的有意偏离**：旧版把片头留白（`LeadS = 0.3`）
也加在首格的 `show_start_s` 上，于是成片开头 0.3 秒没有任何画面——实机抽帧
确认为纯黑。留白是音频的事（开口前先静一拍），画面应当从 0 秒就在。
现首格 `show_start_s = 0` 并把这 0.3 秒吸收进自身时长，台词起点一律不动。
`TestBuildTimeline_与旧实现逐值一致` 记录了这处偏离及其理由。

#> **踩过的坑:DeepSeek 的 `max_tokens` 是「思考 + 正文」共用的。**
> `usage.completion_tokens_details.reasoning_tokens` 是 `completion_tokens` 的明细项,
> 而 v4 系列 `thinking.type` 默认 `enabled`。曾经给它设过 8192 的「合理默认值」,
> 结果正文只用了约 3000 token 却照样 `finish_reason=length`——预算被思考吃光了。
> 思考消耗不可预测,任何固定上限都是在赌。默认不发送该参数。

## 5.11 日志与错误码（`internal/logx`）

- `log/slog` + 自实现滚动（单文件 10MB × 5）写 `~/.huaben-factory/logs/app.log`；
- **禁止**记录密钥与提示词全文（debug 开关打开时才记提示词前 80 字符）；
- 统一错误码：`DEEPSEEK_KEY_INVALID` / `ARK_KEY_INVALID` / `TTS_AUTH_FAILED` / `RATE_LIMIT` / `CONTENT_REJECTED` / `NETWORK_UNREACHABLE` / `FFMPEG_MISSING` / `FFMPEG_FAILED` / `SCHEMA_INVALID` / `CANCELED`，前端按码给差异化 UI 与操作建议。

---

## 6. 前端设计（Vue 3）

### 6.1 技术选型

| 项 | 选择 | 说明 |
|---|---|---|
| 脚手架 | `wails3 init -n huaben-factory -t vue` | 官方 Vue 模板，默认 TypeScript |
| 框架 | Vue 3 + `<script setup>` + TypeScript | — |
| 构建 | Vite（模板自带） | `wails3 dev` 起前端 dev server（默认端口 9245） |
| 运行时 | `@wailsio/runtime` | Events / Dialog / Window 等前端侧 API |
| 绑定 | `frontend/bindings/**`（`wails3 generate bindings` 生成） | 带完整 TS 类型，含 Go struct 的 TS 映射 |
| 路由 | Vue Router（hash 模式） | WebView 下 history 模式易出问题 |
| 状态 | Pinia | — |
| UI 库 | Naive UI（待 PRD Q4 确认） | 体积小、主题变量完善、暗色开箱即用 |
| 样式 | CSS 变量 + 少量 SCSS；沿用旧项目 `design/` 视觉稿 | — |

> **模型类型**：v3 会把 Go 的 struct 一并生成 TS 类型（`bindings/**/models.ts`），
> 前端不需要手写 `Story`/`Panel` 的 interface——这是相比旧版 REST 客户端最大的省力点，
> 也意味着 **Go 结构体改了要重跑 `wails3 generate bindings`**（`wails3 dev` 会自动跑）。

### 6.2 路由与页面

```
/                       → 重定向（首启未配置 → /setup，否则 → /projects）
/setup                  → SetupWizard（欢迎 → 密钥 → ffmpeg 自检 → 完成）
/projects               → ProjectsView（一级：项目列表）
/p/:pid/stories         → StoriesView（二级：故事列表）
/p/:pid/s/:sid          → StoryWorkbench（5 步向导，子路由 ?step=1..5）
/settings               → SettingsView（动态表单 + 连通性测试）
/about                  → AboutView
```

### 6.3 Store 划分

| Store | 职责 |
|---|---|
| `config` | 配置元数据与取值、密钥掩码、ffmpeg 状态、连通性测试结果 |
| `projects` | 项目列表、当前项目 |
| `story` | 当前故事全量快照（storyboard/stages）、派生的进度与可运行性 |
| `events` | 订阅 `story:<sid>`，把事件 reduce 进 `story` store；断线/切换故事时重订阅 |

**事件 reducer 契约**：先 `StoryService.Get()` 取快照写入 store，再 `Events.On` 增量覆盖；离开工作台时调用 `Events.On` 返回的解绑函数，避免多故事事件串台。

### 6.4 工作台的 5 步

| 步 | 组件 | 关键交互 |
|---|---|---|
| 基本信息 | `StoryBasicInfo.vue`（复用 `StoryForm.vue`） | 步骤条分隔线左侧的同级视图，无序号无状态；字段：标题/内容来源/时长/画幅/画风，**不含角色**；右栏为改动影响表 |
| ① 剧本分镜 | `StepStoryboard.vue` + `CharacterRoster.vue` | 左栏角色表（编剧产出，可增删改）+ 分镜清单；右栏逐格编辑。改角色 `appearance_en` 会同步各格提示词，须使 image 起下游失效 |
| ② 画面 | `StepPanels.vue` | 网格缩略图 + 状态徽标；单格重生成（可改 seed/提示词）；大图灯箱；批量勾选重跑 |
| ③ 配音 | `StepAudio.vue` | 按格分组的台词行；音色选择与试听；单句重合成；行内播放器 |
| ④ 字幕时间轴 | `StepTimeline.vue` | 横向轨道（格区间 + 句区间），**点击色块即定位并试听该句；不提供整条播放**（前端多轨调度会累积漂移）；SRT 预览与导出 |
| ⑤ 合成导出 | `StepExport.vue` | 合成进度 + 取消；`<video>` 播放成片并标注字幕烧录状态；`另存为…` / `导出字幕` / `素材归档` / `在访达中显示`。**不设「导出成片」**——成片已在 output/ 下，另存为即拷贝 |

顶部固定：面包屑 + 故事级状态 + 执行按钮；底部为本步状态栏（详见 PRD FR-8.3b/d）。

---

## 7. 打包与分发

v3 用 [Task](https://taskfile.dev) 作构建系统，`wails3 build` / `wails3 package` 是它的包装；
更细的平台任务（universal、dmg、msix）只能用 `wails3 task <name>` 调。

### 7.1 常用命令

日常开发用根目录的 `Makefile`（`make` 无参数看全部目标）：

```bash
make deps        # 装前端依赖
make dev         # 热重载调试：改 Vue 即时生效，改 Go 自动重启
make run         # 构建后直接运行，接近成品行为
make doctor      # 各通道就绪度 + 不计费的连通性自检
make demo        # 演示后端跑完整流水线到成片，不联网不计费
make check       # 提交前：格式化 + vet + vue-tsc + 单测
```

Makefile 只是把最常用的几条包一层，底层构建仍由 wails3 的 Taskfile 承担
（`build/` 下按平台分文件）。需要打包、签名、交叉编译时直接用下面的原始命令：

```bash
wails3 doctor                      # 环境体检
wails3 dev                         # 开发模式（热重载，自动重生成 bindings）
wails3 build                       # 构建当前平台 → bin/
wails3 package GOOS=windows        # NSIS 安装器 → build/windows/nsis/<AppName>-installer.exe
wails3 package GOOS=darwin         # .app 包 → bin/<AppName>.app
wails3 task darwin:package:universal   # arm64 + amd64 通用二进制的 .app
wails3 task darwin:package:dmg         # 建 .app 后打成带背景图的 DMG
wails3 task darwin:sign                # 签名
wails3 task darwin:sign:notarize       # 公证
wails3 task windows:sign               # 签名 exe
wails3 task windows:sign:installer     # 签名安装器
wails3 task --list                     # 看全部可用任务
```

### 7.1b 无头验证入口（`cmd/hbfctl`）

工作台 UI（M4）落地前，GUI 里点不到流水线与连通性自检，但这些能力已经可用。
`hbfctl` 读写与 GUI **完全相同**的 `~/.huaben-factory` 与同一份钥匙串条目，
因此在它这里验证通过的配置，GUI 直接可用——不是一套平行的测试装置。

```bash
go build -o bin/hbfctl ./cmd/hbfctl

bin/hbfctl doctor                  # 各通道就绪度 + 连通性自检（不计费），全通才退出 0
bin/hbfctl secret ark_gateway_key  # 从标准输入读密钥，不进 shell 历史；回显掩码
bin/hbfctl run "光合作用是怎么回事"  # 跑到成片，实时打印阶段/分镜/台词/合成进度
```

`run` 固定用 `hbfctl/verify` 这一条故事：同主题续跑未完成的阶段，换主题则整条失效重跑，
反复验证不会在数据目录里堆项目。中断（Ctrl-C）走正常取消路径——已完成的阶段保留，
运行中的回到 pending，与 GUI 的取消语义一致。

### 7.2 构建矩阵

| 目标 | 命令 | 产物 |
|---|---|---|
| macOS 通用 | `wails3 task darwin:package:universal` | `bin/话本工厂.app`（arm64 + amd64） |
| macOS DMG | `wails3 task darwin:package:dmg` | 带背景图与 Applications 软链的 `.dmg` |
| Windows x64 | `wails3 package GOOS=windows` | `.exe` + NSIS 安装器 |
| Windows ARM64 | `wails3 package GOOS=windows GOARCH=arm64` | 同上（v3 原生支持 Win ARM64） |
| （可选）MSIX | `wails3 package GOOS=windows FORMAT=msix` | 需 Windows SDK 的 `makeappx.exe` |

**交叉编译**（相比 v2 的重要变化）：v3 支持从任意宿主构建各平台产物——
Windows 目标默认无需 CGO，直接交叉编译；macOS/Linux 目标需先 `wails3 task setup:docker`
（约 800MB 镜像）走 Docker 编译。

**但 DMG 必须在 macOS 上生成**（依赖 hdiutil / Finder 工具链），且交叉编译出的 macOS
二进制没有签名，必须拿到 Mac 上签。所以 CI 仍建议双 runner。

### 7.3 平台细节

**macOS**
- `build/darwin/Info.plist`：Bundle ID、版本、`LSMinimumSystemVersion`（部署目标可低到 10.13）；
- 图标：`build/appicon.png` → `wails3 task common:generate:icons` 产出 `darwin/icons.icns` 与 `windows/icon.ico`；
- 签名与公证在 `build/darwin/Taskfile.yml` 里配 `SIGN_IDENTITY` / `ENTITLEMENTS` / `KEYCHAIN_PROFILE`；
  凭据用 `xcrun notarytool store-credentials` 或 `wails3 setup signing` 预存；
- **未签名版本**：用户会看到"应用已损坏"，需在下载页写明 `xattr -cr /Applications/话本工厂.app`；
- DMG 资产（背景图 `dmg-background.png`、卷图标、文件图标）都在 `build/darwin/` 下，直接替换即可。

**Windows**
- 版本与公司信息在 `build/windows/info.json`；安装器脚本在 `build/windows/nsis/project.nsi`（可改安装目录、快捷方式、许可协议）；
- WebView2：`wails3 package` 会生成 bootstrapper，缺运行时时联网下载；需要离线安装包则换 Microsoft 的 Evergreen Standalone Installer；
- 打包机需装 NSIS（`winget install NSIS.NSIS`），否则报 `makensis not found`；
- 签名在 `build/windows/Taskfile.yml` 配 `SIGN_CERTIFICATE` / `SIGN_THUMBPRINT` / `TIMESTAMP_SERVER`；无证书则 SmartScreen 会告警。

**通用**
- 应用元信息（名称、Bundle ID、版本、作者）集中在 `build/config.yml`，改完跑 `wails3 task common:update:build-assets` 同步到各平台文件；
  > ⚠️ **实测坑**：`wails3 init` 的 `-productname` 等参数只写进了 `build/darwin/Info.plist` 与 `build/windows/info.json`，**没有写进 `build/config.yml`**（那里仍是 `My Product` / `com.mycompany.myproduct`）。由于 `update:build-assets` 是以 config.yml 为准反向覆盖平台文件的，不同步的话，任何人跑一次该任务就会把正确的元信息刷回占位值。工程初始化时已手工同步，改元信息请以 config.yml 为准。
- 体积：不建议用 UPX 压缩——会显著提高被杀软误报的概率。

### 7.4 CI（GitHub Actions 草案）

```yaml
strategy:
  matrix:
    include:
      - os: macos-14        # 出 .app（universal）+ .dmg（DMG 只能在 mac 上做）
      - os: windows-latest  # 出 .exe + NSIS 安装器
steps:
  - setup-go (1.25)
  - setup-node
  - go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0-beta.16   # ★ 锁版本，不用 @latest
  - wails3 doctor
  - mac:  wails3 task darwin:package:universal && wails3 task darwin:package:dmg
  - win:  wails3 package GOOS=windows
  - upload-artifact
```

> **锁版本**：v3 目前每 1–2 天出一个 beta，CI 与本地都必须锁到同一个 tag，
> 否则会出现"昨天能构建今天不行"。升级 beta 走独立分支验证后再合。

## 8. 测试策略

| 层 | 覆盖 | 手段 |
|---|---|---|
| 单元 | 时间轴计算、文本规整与断句、缓存键、SRT 格式化、状态机迁移、路径穿越防护 | `go test`；**时间轴与断句用旧 Python 实现的输出做黄金样本比对**（防移植漂移，对应 R9） |
| Provider | DeepSeek/Seedream/TTS 的请求构造、重试矩阵、错误码映射 | `httptest.Server` 打桩（含 429/401/5xx/超时） |
| 编排 | 阶段依赖、缓存 `skipped`、单步重跑、部分失败转 `partial`、取消传播 | fake Provider + 临时目录 |
| 合成 | filter_complex 生成正确性（快照测试）、编码器回退、进度解析 | 生成命令字符串断言 + 小样本真跑 |
| 前端 | 事件 reducer 幂等、表单校验 | Vitest |
| 端到端冒烟 | fake Provider 全链路（无网络）产出一条 3 格短片 | `go test -tags smoke` |
| 兼容性 | 旧项目 `whiteboard-video` 的 `story.json` 能被新客户端正确读出并续跑 | 固定样本回归 |
| 手工 | 干净 mac / 干净 win 虚拟机的安装—首启—出片全流程 | 发版前必做（验收 1、9、10） |

---

## 9. 与旧项目的映射

见 [migration.md](./migration.md)。要点：Python 的 `app/services/*` 与 `app/orchestration/*` 逻辑等价迁移到 Go 的 `internal/pipeline` 与 `internal/orchestr`；`app/providers/{image/sdxl_local, tts/cosyvoice2, tts/f5tts, composer/remotion}` 与 `services/{model_manager, dep_manager, device, env_status}` 整体删除；React 的 `StoryWizard.tsx`（776 行单文件）拆成 5 个步骤组件。

---

## 10. 实施顺序（对应 PRD §9 里程碑）

| 里程碑 | 任务 |
|---|---|
| **M1 骨架** | `wails3 init -n huaben-factory -t vue` + 锁定 beta 版本 → model/store（含旧格式兼容读） → 6 个 Service 门面与 `generate bindings` → 事件总线 → ArtifactService Route → fake Provider 三件套 → 前端路由与 5 步空壳 → fake 端到端跑通 |
| **M2 在线能力** | deepseek.go（含 Schema 自愈）→ seedream.go（含定妆图/缓存）→ volc.go（含音色列表/试听）→ 设置页动态表单 + 密钥钥匙串 + 连通性测试 |
| **M3 合成** | ffbin 探测 → ffprobe 时长 → timing（黄金样本比对）→ render 字幕位图 → ffmpeg 单遍合成 + 进度 + 取消 |
| **M4 体验** | 5 步全功能、单步重跑与下游失效、错误面板与错误码 UI、原生对话框与"在文件夹中显示"、单实例与退出确认 |
| **M5 打包** | 图标与元信息 → mac universal + DMG → win NSIS + WebView2 → CI 矩阵 → （可选）签名公证 → 安装文档与干净机验证 |

---

## 附录：主要依赖

| 依赖 | 版本/说明 | 用途 |
|---|---|---|
| `github.com/wailsapp/wails/v3` | v3.0.0-beta.16（锁定） | 客户端框架 |
| `github.com/wailsapp/wails/v3/cmd/wails3` | 同上 | CLI（init / dev / build / package / generate bindings / doctor） |
| Go | **1.25+** | v3 Beta 的最低要求 |
| Task | 随 wails3 内置调用 | 构建系统 |
| `@wailsio/runtime` | npm | 前端 Events / Dialog / Window API |
| `golang.org/x/sync`（errgroup / semaphore） | — | 并发编排与闸门 |
| `github.com/coder/websocket` | — | 火山方舟 Realtime TTS 的 WebSocket 会话 |
| `github.com/fogleman/gg` | — | 字幕位图渲染 |
| `github.com/zalando/go-keyring` | — | 系统钥匙串（macOS Keychain / Windows 凭据管理器） |
| `github.com/google/uuid` | — | ID 生成 |
| `log/slog` | 标准库 | 结构化日志 |
| 外部：`ffmpeg` / `ffprobe` | 用户自行安装 | 时长探测与视频合成 |
| 构建期：NSIS | Windows 打包机 | 生成安装器 |
| 构建期：Xcode CLT | macOS 打包机 | CGO 编译、签名、DMG |
