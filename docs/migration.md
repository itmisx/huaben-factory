# 重构迁移映射：whiteboard-video → 话本工厂

| 项目 | 内容 |
|---|---|
| 源 | `../whiteboard-video`（Python 3.12 + FastAPI + React + Remotion，约 9.5k 行） |
| 目标 | `huaben-factory`（**Wails v3 Beta** + Go 1.25+ + Vue 3） |
| 关联 | [PRD](./requirements.md) · [技术方案](./technical-design.md) |

本文档的用途：逐文件说明**移植 / 重写 / 删除**的判定，避免重构过程中遗漏能力或误保留已废弃的分支。

---

## 1. 判定总览

| 处置 | 含义 | 文件数量级 |
|---|---|---|
| ⟳ **等价移植** | 逻辑不变，语言从 Python 换成 Go，需用黄金样本比对输出 | 约 15 个 |
| ✎ **重写** | 目标能力保留，但实现方式随架构改变（HTTP→Bindings、Remotion→ffmpeg） | 约 12 个 |
| ✕ **删除** | 本地模型路线取消后整块失效 | 约 15 个 |
| ✚ **新增** | 桌面端特有能力 | 约 8 个 |

---

## 2. 后端逐文件映射

### 2.1 编排与状态（⟳ 核心资产，务必逐行对齐）

| 旧文件 | 行数 | 处置 | 新位置 | 说明 |
|---|---|---|---|---|
| `app/schemas/storyboard.py` | 248 | ⟳ | `internal/model/*.go` | JSON tag 必须与旧序列化结果一致（磁盘兼容） |
| `app/schemas/events.py` | 30 | ✎ | `internal/orchestr/bus.go` | SSE 信封 → Wails 事件载荷，字段名保留 |
| `app/store/project_store.py` | 258 | ⟳ | `internal/store/{registry,project_store,story_store}.go` | 原子写、registry、删除语义照搬 |
| `app/store/cache.py` | 83 | ⟳ | `internal/store/cache.go` | 缓存键算法必须一致，否则旧缓存全部失效 |
| `app/store/settings_store.py` | 65 | ✎ | `internal/config/settings.go` | 密钥拆出走钥匙串 |
| `app/orchestration/pipeline.py` | 295 | ⟳ | `internal/orchestr/{runner,stages}.go` | 阶段状态机、单步重跑、下游失效逻辑 |
| `app/orchestration/event_bus.py` | 45 | ✎ | `internal/orchestr/bus.go` | asyncio 队列 → channel + EventsEmit |
| `app/services/timing.py` | 109 | ⟳ | `internal/pipeline/timing.go` | **常量 LEAD_S=0.3 / GAP_S=0.35 不得改动** |
| `app/services/audio_utils.py` | 57 | ⟳ | `internal/pipeline/speech.go` | 时长探测改用 ffprobe |
| `app/config.py` | 285 | ✎ | `internal/config/*.go` | `CONFIG_FIELDS` 元数据驱动表单的思路保留；SDXL/本地 TTS 字段删除 |
| `app/state.py` | 45 | ✎ | `internal/bootstrap.go` | 全局单例 → 依赖容器，构造后注入各 Service |

### 2.2 服务层

| 旧文件 | 行数 | 处置 | 新位置 | 说明 |
|---|---|---|---|---|
| `app/services/image.py` | 425 | ✎ | `internal/pipeline/image.go` | 保留：定妆图、缓存、seed 回写；删除：SDXL 分支、IP-Adapter、设备选择、用量记账 |
| `app/services/speech.py` | 203 | ✎ | `internal/pipeline/speech.go` | 保留：文本规整、断句、逐句产物；重写：引擎从本地改在线 |
| `app/services/frame_render.py` | 86 | ✎ | `internal/render/subtitle.go` | Pillow 画整帧 → gg 画字幕条（仅字幕区大小） |
| `app/api/stories.py` | 345 | ✎ | `internal/services/story_service.go` | REST handler → Service 导出方法；路径参数校验保留 |
| `app/api/projects.py` | 76 | ✎ | `internal/services/project_service.go` | 同上 |
| `app/api/config_api.py` | 187 | ✎ | `internal/services/config_service.go` | 掩码回显、留空即保持、重置逻辑保留 |
| `app/api/voices.py` | 211 | ✎ | `internal/services/voice_service.go` | 本地音色文件库 → 在线音色列表 + 试听；上传参考音频降级为 P1（音色复刻） |
| `app/api/events.py` | 51 | ✕→✚ | `internal/orchestr/bus.go` | SSE 端点消失，改 `app.Event.Emit` |
| `app/main.py` | 50 | ✎ | `main.go` | uvicorn app → `application.New(Options{Services…})` + 建窗口 + `Run()` |
| `cli.py` | — | ✕ | — | v1.0 不做 CLI（PRD Q7）；核心逻辑与 UI 解耦，后续可低成本补 |

### 2.3 Provider 层

| 旧文件 | 行数 | 处置 | 新位置 |
|---|---|---|---|
| `providers/text/base.py` + `deepseek.py` + `fake.py` | 323 | ⟳ | `internal/provider/text/{iface,deepseek,fake}.go` |
| `providers/image/base.py` + `seedream.py` + `fake.py` | 329 | ⟳ | `internal/provider/image/{iface,seedream,fake}.go` |
| `providers/image/sdxl_local.py` | 391 | ✕ **删除** | — （决策 D2：图像仅在线） |
| `providers/tts/base.py` + `fake.py` | 107 | ✎ | `internal/provider/tts/{iface,fake}.go` |
| `providers/tts/f5tts.py` | 181 | ✕ **删除** | — （决策 D3） |
| `providers/tts/cosyvoice2.py` | 61 | ✕ **删除** | — （决策 D3） |
| — | — | ✚ **新增** | `internal/provider/tts/ark_realtime.go`（火山方舟 doubao-tts，WebSocket 会话，复用 Ark Key） |
| — | — | ✚ **新增（P1）** | `internal/provider/tts/openspeech_v3.go`（HTTP 备选后端） |
| — | — | ✚ **新增（P1）** | `internal/provider/tts/localhttp.go`（对接用户自建本地 TTS 服务） |
| `providers/composer/base.py` | 44 | ⟳ | `internal/provider/composer/iface.go` |
| `providers/composer/ffmpeg.py` | 150 | ✎ **重写** | `internal/provider/composer/ffmpeg.go`（逐段编码+concat → 单遍 filter_complex） |
| `providers/composer/remotion.py` | 122 | ✕ **删除** | — （决策 D4） |
| `providers/composer/fake.py` | — | ⟳ | `internal/provider/composer/fake.go` |

### 2.4 本地模型基础设施（整块删除）

| 旧文件 | 行数 | 原职责 | 删除理由 |
|---|---|---|---|
| `app/services/model_manager.py` | 519 | HuggingFace 模型下载/校验/切换 | 无本地模型可下 |
| `app/services/dep_manager.py` | 174 | 运行时 pip 安装重依赖 | 无 Python 运行时 |
| `app/services/device.py` | 95 | cuda/mps/cpu 设备选择 | 无本地推理 |
| `app/services/env_status.py` | 208 | Python/Node/venv 环境体检 | 依赖只剩 ffmpeg，由 `internal/ffbin` 替代（约 80 行） |
| `app/services/proc_env.py` | 41 | 子进程环境变量拼装 | 同上 |
| `app/api/models_api.py` | 64 | 模型管理 REST | 随模块删除 |
| `app/api/deps_api.py` | 37 | 依赖安装 REST | 随模块删除 |
| `renderer/`（整个 Remotion 工程） | 约 250 | React 视频合成 | 决策 D4 |
| `scripts/start.sh` | — | bash 一键启动 | 客户端不需要 |
| `scripts/penpot/*` | 约 12 个文件 | 设计稿生成脚本 | 与运行时无关，不迁移（`design/*.png` 视觉稿保留参考） |

> 合计删除约 **1900 行 Python + 250 行 TS**，另减少三套运行时依赖。

---

## 3. 前端映射（React → Vue 3）

| 旧文件 | 行数 | 处置 | 新位置 |
|---|---|---|---|
| `src/App.tsx` | 224 | ✎ | `src/App.vue` + `src/router/index.ts` |
| `src/api/client.ts` | 340 | ✎ **大幅缩水** | `src/api/index.ts`：fetch+SSE 手写客户端 → `frontend/bindings/**` 自动生成 + `Events.On`；TS 类型也由 Go struct 自动生成，不再手写 |
| `src/components/StoryWizard.tsx` | **776** | ✎ **拆分** | `views/StoryWorkbench.vue` + `components/workbench/Step{Storyboard,Panels,Audio,Timeline,Export}.vue` |
| `src/components/ProjectsPage.tsx` | 172 | ✎ | `views/ProjectsView.vue` |
| `src/components/StoriesPage.tsx` | 156 | ✎ | `views/StoriesView.vue` |
| `src/components/SettingsPage.tsx` | 304 | ✎ | `views/SettingsView.vue`（元数据驱动表单保留） |
| `src/components/Sidebar.tsx` | 319 | ✎ | `components/common/AppSidebar.vue` |
| `src/components/AppShell.tsx` | 64 | ✎ | `App.vue` 布局 |
| `src/components/VoicePanel.tsx` | 155 | ✎ | `components/VoicePicker.vue`（本地音色库 → 在线音色列表） |
| `src/components/ModelPanel.tsx` | 224 | ✕ **删除** | 无本地模型 |
| `src/components/DepPanel.tsx` | 132 | ✎ **大幅简化** | `components/FfmpegGuide.vue`（多依赖体检 → 单一 ffmpeg 引导） |
| `src/components/EnvStatus.tsx` | 109 | ✎ | 合并进 `FfmpegGuide.vue` 与关于页 |
| `src/theme.ts` | 103 | ✎ | `src/styles/tokens.css`（CSS 变量 + Naive UI 主题覆盖） |
| `src/components/icons.tsx` | 84 | ⟳ | `src/components/icons/*.vue` |
| — | — | ✚ **新增** | `views/SetupWizard.vue`（首启配置向导） |
| — | — | ✚ **新增** | `components/TimelineTrack.vue`（时间轴可视化，旧版没有） |

---

## 3.1 Wails v3 带来的额外简化

选 v3 而非 v2，对这次迁移的直接影响：

| 旧版做法 | v3 做法 | 省掉的东西 |
|---|---|---|
| FastAPI 路由 + 手写 `client.ts`（340 行）+ 手写 TS 接口类型 | Service 导出方法 → `wails3 generate bindings` 自动生成调用与类型 | 整个 HTTP 客户端层与两套并行维护的类型定义 |
| SSE 端点 + EventSource 重连逻辑 | `app.Event.Emit` / `Events.On` | 连接管理、重连、心跳 |
| `/artifacts` FastAPI 端点 + Range 手动处理 | 带 `Route` 的 Service + `http.ServeFile` | Range/缓存头的手写实现 |
| lifespan 事件 + 全局单例 | `ServiceStartup` / `ServiceShutdown` | 启动顺序与清理的手工编排 |
| 无（v2 也没有） | `SingleInstanceOptions` 内置单实例 | 自己实现文件锁/命名管道 |
| bash `start.sh` 一键脚本 | Taskfile + `wails3 dev/build/package` | 平台特定的启动脚本 |

**代价**：v3 处于 Beta（约 1–2 天一个版本），必须锁版本并把 Wails 相关代码限制在
`internal/services` + `main.go` 这一薄层，见 PRD 风险 R11。

---

## 4. 数据兼容性

**要求（PRD D5）**：新客户端能直接打开旧项目的工作目录。

| 结构 | 兼容处理 |
|---|---|
| `registry.json` | 格式不变，直接读；新客户端的应用数据目录与旧仓库 `data/` 不同，需提供"添加已有项目目录"入口（PRD Q8） |
| `project.json` | 字段不变 |
| `story.json` / `storyboard.json` | 字段不变；`panel.image_backend` 若为 `sdxl_local`，读入时保留原值但重生成时一律走 seedream |
| `character.voice_ref` | 旧值是本地 wav 路径 → 新版忽略（除非启用 local_http 通道），UI 提示"该角色需重新选择在线音色" |
| `panels/*.png`、`audio/*.wav`、`subtitle.srt`、`captions.json` | 直接复用，不需重生成 |
| `usage.jsonl` | **不再产生**；旧文件保留在原地不读不写（用量记账已从产品中移除） |
| `data/cache/` | 图像缓存键算法保持一致即可命中；音频缓存因引擎变更**必然全部失效**（属预期） |

**回归样本**：从旧项目取一个已跑完的故事目录，作为固定测试样本纳入 CI（技术方案 §8 兼容性一行）。

---

## 5. 移植风险清单

| # | 风险 | 应对 |
|---|---|---|
| P1 | 时间轴/断句算法在 Go 里出现微小偏差，导致字幕错位 | 用旧 Python 实现对同一份输入产出黄金样本，Go 侧单测比对（技术方案 §8） |
| P2 | 缓存键算法不一致 → 旧缓存全部失效、重复请求 | 缓存键单测同样用黄金样本比对 |
| P3 | `story.json` 字段名拼写漂移导致旧数据读不出 | 用旧项目真实 `story.json` 做反序列化回归测试 |
| P4 | ffmpeg 合成从"分段 concat"改成"单遍 filter_complex"引入新 bug（时长截断、音画不同步） | 保留旧实现踩过的两个坑作为断言：不得用 `-shortest`；`amix` 必须 `normalize=0` |
| P5 | 776 行的 `StoryWizard.tsx` 拆分时漏掉边缘交互 | 拆分前先把该文件的交互点列成清单逐条对照验收 |
| P6 | 在线 TTS 的音色体系与旧版"参考音频克隆"语义不同，角色配置迁移不上 | 明确降级策略：旧 `voice_ref` 保留但不生效，UI 引导重新选音色 |
