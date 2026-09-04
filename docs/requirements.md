# 话本工厂 Huaben Factory —— 需求文档（PRD）

| 项目 | 内容 |
|---|---|
| 文档版本 | v1.0（草案，待评审） |
| 更新日期 | 2026-09-04 |
| 产品定位 | 把「一句话主题 / 一段文字」变成**白板手绘漫画风格分镜视频**的**桌面客户端** |
| 技术形态 | **Wails v3（Beta）**（Go 1.25+）+ Vue 3 单体桌面应用，打包为 macOS `.app/.dmg` 与 Windows NSIS 安装包 |
| 来源 | 重构自 `../whiteboard-video`（Python FastAPI + React Web 服务，PRD v0.5 / 技术方案 v0.2） |
| 关联文档 | [技术方案](./technical-design.md) · [重构迁移映射](./migration.md) |

---

## 0. 本次重构的定性

旧项目 `whiteboard-video` 是一套 **本地 Web 服务**：Python/FastAPI 后端 + React 前端 + Remotion(Node) 渲染器 + 本地 SDXL/TTS 模型。产品能力已验证，但**交付形态**存在硬伤：

| 旧形态痛点 | 后果 |
|---|---|
| 三套运行时（Python 3.12 + Node + venv）+ 一键脚本 | 非开发者装不上；`start.sh` 是 bash，Windows 不可用 |
| 本地 SDXL / CosyVoice2 / F5-TTS（PyTorch） | 需下载 7GB+ 权重、纯 CPU 单张出图数分钟，实际不可用 |
| Remotion 渲染需 Node + Chromium | 又一层重依赖，跨平台打包成本高 |
| 浏览器沙箱 | 无法真正"选择本地工作目录"，只能填路径字符串 |

**重构目标：把它做成一个双击就能用的客户端。** 手段是砍掉全部本地重模型与重运行时，把编排逻辑用 Go 重写进 Wails 单二进制，算力全部外包给在线 API，只保留一个外部依赖（系统 ffmpeg）。

### 0.1 关键技术决策（已定）

| # | 决策 | 结论 | 理由 |
|---|---|---|---|
| D1 | 客户端框架 | **Wails v3（Beta，锁定 v3.0.0-beta.16）+ Vue 3 + TypeScript** | 单 Go 二进制、原生 WebView（不带 Chromium）、体积 10–20MB；选 v3 而非 v2 是为了 Service 架构、多窗口、内置系统托盘/单实例、Task 构建系统与更完整的 TS 绑定生成——代价是 Beta 期需锁版本（见 R11） |
| D2 | 图像生成 | **仅在线 Seedream（火山方舟）**，删除本地 SDXL 后端 | 用户明确要求；CPU 本地出图数分钟/张不具备可用性 |
| D3 | 语音合成 | **在线为主（火山方舟 `doubao-tts`）**，Provider 层预留 `local_http` 后端 | 不打包任何 Python 运行时；离线诉求由"对接用户自建本地 TTS 服务"兜底 |
| D3b | 语音接入形态 | **形态 B：火山方舟 Realtime API**（`wss://ai-gateway.vei.volces.com/v1/realtime?model=doubao-tts`，鉴权 `Authorization: Bearer $ARK_API_KEY`） | 与 Seedream **共用同一个 Ark API Key**，配置页只填一份凭据；代价是 WebSocket 事件协议而非单次 HTTP POST（见 §5.4 与技术方案 §5.6） |
| D4 | 视频合成 | **调用系统 ffmpeg**，删除 Remotion | 不打包 ffmpeg 二进制（体积/授权/签名成本）；启动自检 + 缺失引导安装 |
| D5 | 数据格式 | **磁盘布局与 JSON Schema 与旧项目保持兼容** | 旧项目已有产物可被新客户端直接打开，重构不作废历史数据 |
| D6 | 通信方式 | Wails Bindings（替代 REST）+ Runtime Events（替代 SSE） | 去掉 HTTP 层，无端口占用、无跨域、无"后端起没起来"问题 |

### 0.2 相对旧版的能力增减

| 能力 | 旧版 | 新版 | 说明 |
|---|---|---|---|
| 编剧（DeepSeek） | ✅ | ✅ 保留 | 逻辑等价移植到 Go |
| 生图（Seedream API） | ✅ | ✅ 保留 | 唯一图像后端 |
| 生图（本地 SDXL / IP-Adapter / LoRA） | ✅ | ❌ **删除** | D2 |
| 配音（本地 CosyVoice2 / F5-TTS） | ✅ | ❌ **删除**（改在线） | D3 |
| 配音（在线 TTS） | ❌ | ✅ **新增** | 火山方舟 `doubao-tts`（复用 Ark Key） |
| 配音（对接自建本地 TTS 服务） | ❌ | 🅿️ P1 预留接口 | D3 |
| 字幕/时间轴 | ✅ | ✅ 保留 | 算法等价移植 |
| 合成（Remotion） | ✅ | ❌ **删除** | D4 |
| 合成（ffmpeg） | ✅ 兜底 | ✅ **升为唯一主路径** | 单遍 filter_complex 重写，质量与动效提升 |
| 本地模型下载器 / 依赖安装器 | ✅（两大模块） | ❌ **整块删除** | 无本地模型可下 |
| 项目/故事两级模型、断点续跑、单步重跑、缓存、用量记账 | ✅ | ✅ 全部保留 | 产品核心，不动 |
| 原生目录选择器 / 系统文件管理器跳转 | ❌ | ✅ **新增** | 桌面端红利 |
| 密钥系统钥匙串存储 | ❌（0600 文件） | ✅ **新增** | 桌面端红利 |
| 安装包（dmg / exe） | ❌ | ✅ **新增** | 本次重构的核心交付 |
| 单实例锁 / 系统托盘 / 多窗口 | ❌ | ✅ 框架内置 | Wails v3 一等公民能力，按需启用 |

---

## 1. 项目概述

### 1.1 一句话

> 输入一个主题，客户端自动完成 **编剧 → 分镜 → 生图 → 配音 → 字幕 → 合成**，产出一条带字幕的白板手绘漫画风 MP4，全部素材落在用户自选的本地目录里。

### 1.2 目标（G）

| # | 目标 | 验收锚点 |
|---|---|---|
| G1 | 一句话主题 → 完整成片 | 端到端 60s 视频，无需人工介入即可跑通 |
| G2 | 画风统一 | ≥80% 分镜无明显风格漂移，画面内无乱码文字 |
| G3 | 多角色叙事 | 旁白 + ≤4 角色，各自独立音色 |
| G4 | **零本地算力** | 不装 Python/Node/模型权重；本机只做 I/O 与 ffmpeg 编码 |
| G5 | 素材可复用 | MP4 + 分镜 PNG + 逐句 WAV/MP3 + SRT 全部落盘 |
| G6 | 可编辑可重跑 | 任一分镜/台词/音色可单独重生成，不重跑整条流水线 |
| G7 | **开箱即用的客户端** | mac/win 双平台安装包，首次启动只需填 API Key（+ 装 ffmpeg） |

### 1.3 非目标

- 不做真人实拍、3D 动画、逐帧手绘笔触动画（仅静帧 + 入场动效）；
- 不做云端 SaaS / 多用户 / 登录体系；
- 不做本地大模型推理（图像、语音均不在本机跑）；
- 不打包 ffmpeg 二进制（D4；仅检测与引导）；
- 不做与剪映 / PR 的插件级联动（导出通用 MP4 + SRT 即可）；
- 不做自动更新通道（v1.0 手动下载新版本，见 Q5）；
- **不做移动端**（iOS / Android）：本项目只交付 macOS 与 Windows 桌面客户端。Wails v3 脚手架自带的 `build/ios`、`build/android` 目录与对应 Taskfile 引用已从工程中移除。

---

## 2. 名词定义

| 术语 | 定义 |
|---|---|
| 白板漫画 | 白底、黑色线稿为主的简笔漫画画面（可少量淡色点缀） |
| 项目 Project | **一级组织单元**（一组漫画）。可命名并绑定一个**本地工作目录 work_dir**，素材与产出全部在该目录内，系统不复制 |
| 故事 Story | **二级工作单元**（一条视频）。从编剧到成片的完整流水线状态归属故事，位于 `<work_dir>/stories/<story_id>/` |
| 分镜 Panel | 一段叙事对应的单幅画面，含画面提示词 + 若干台词行 |
| 台词行 Line | 一句旁白或角色对白，是 TTS 与字幕的最小单位 |
| 角色 Character | 固定形象描述 + 固定音色 + 可选参考图的叙事实体 |
| 故事板 Storyboard | 编剧模型产出的结构化 JSON：标题 → 角色表 → 分镜列表 |
| 阶段 Stage | 流水线的五个阶段：`storyboard` / `image` / `audio` / `timing` / `compose` |
| Provider | 可替换的外部能力实现（TextProvider / ImageProvider / TTSProvider / Composer） |

---

## 3. 目标用户与主场景

| 用户画像 | 场景 |
|---|---|
| 知识科普 / 教育创作者 | "用白板漫画讲一分钟光合作用" |
| 自媒体运营 | 长文 → 口播 + 配画短视频 |
| 企业内训讲师 | 培训材料转讲解视频，旁白音色固定 |
| 儿童内容制作者 | 多角色小故事 |

**主流程（端到端）**

```
启动客户端
  └─ 首次：配置向导（填 DeepSeek Key + 火山方舟 Key/语音凭据 → ffmpeg 自检）
     └─ 项目列表（一级）→ 新建项目（命名 + 原生对话框选工作目录）
        └─ 故事列表（二级）→ 新建故事（主题/脚本 + 时长 + 画幅 + 角色）
           └─ 故事工作台（5 步向导）
              ① 编剧分镜 → ② 画面 → ③ 配音 → ④ 字幕时间轴 → ⑤ 合成导出
              （每步可预览、可单步重跑；顶部实时进度）
                 └─ 导出 MP4 / SRT / 素材包，「在文件夹中显示」
```

**次流程（单步修复）**：某格画面不满意 → 只重生成该格；某句语气不对 → 只重合成该句；下游（时间轴/成片）自动标记为待重算。

---

## 4. 总体工作流与模块

```
输入：一句话主题 / 粘贴脚本 / 导入 txt
  │
  ▼  ① 编剧 Agent（DeepSeek API）
     主题 → 角色表 + 分镜列表；每格：中文画面描述 + 英文绘图提示词 + 台词行
  │
  ├─▶ ② 画面生成（Seedream API）        并行
  │     白板风格锚点 + 角色一致性 → panels/pXX.png
  │
  └─▶ ③ 配音生成（火山方舟 doubao-tts）    并行
        逐句合成 → audio/<speaker>_pXX_<n>.wav|mp3
  │
  ▼  ④ 字幕与时间轴
     逐句实测时长（ffprobe）→ 时间线 → subtitle.srt + captions.json
  │
  ▼  ⑤ 视频合成（系统 ffmpeg）
     图序列 + 字幕叠加层 + 多轨混音 → output/project.mp4
```

| 模块 | 职责 | 实现 |
|---|---|---|
| M1 客户端外壳 | 窗口、导航、原生对话框、依赖自检、配置向导、单实例 | Wails v3 + Vue 3 |
| M2 编剧 Agent | 结构化故事板生成、Schema 校验与自愈重试 | Go + DeepSeek（OpenAI 兼容） |
| M3 画面生成器 | 文生图、角色定妆图、参考图一致性、缓存、计费记账 | Go + Seedream（火山方舟） |
| M4 配音生成器 | 文本规整、断句、逐句在线 TTS、音色管理、WebSocket 会话复用 | Go + 火山方舟 doubao-tts |
| M5 时间轴/字幕 | 实测时长、时间线、SRT / captions.json | Go + ffprobe |
| M6 合成器 | 帧渲染（字幕层）+ ffmpeg 单遍合成 | Go（gg/freetype）+ 系统 ffmpeg |
| M7 编排 | 阶段状态机、断点续跑、并发闸、事件广播 | Go（goroutine + semaphore） |
| M8 前端 | 两级导航 + 5 步向导 + 设置页 | Vue 3 + Pinia + Vue Router |
| M9 打包分发 | 双平台构建、图标、安装器、签名 | wails build + NSIS / create-dmg |

---

## 5. 功能需求（P0 必须 / P1 应当 / P2 可选）

### 5.1 M1 客户端外壳 —— 桌面端专属需求

| 编号 | 需求 | 优先级 |
|---|---|---|
| FR-1.1 | 单窗口应用，最小尺寸 1100×720，记忆上次窗口大小/位置 | P0 |
| FR-1.2 | **首启配置向导**：欢迎 → 填 DeepSeek Key → 填火山方舟凭据 → ffmpeg 自检 → 完成；每步可跳过并在设置页补齐 | P0 |
| FR-1.3 | **ffmpeg 依赖自检**：启动时探测 `ffmpeg`/`ffprobe`；未找到时在合成步骤与设置页给出明确引导（macOS `brew install ffmpeg` / Windows `winget install Gyan.FFmpeg`，一键复制命令），并支持**手动指定可执行文件路径** | P0 |
| FR-1.3b | macOS GUI 进程不继承 shell PATH，探测必须额外覆盖 `/opt/homebrew/bin`、`/usr/local/bin`；Windows 额外覆盖常见安装目录与 winget 链接目录 | P0 |
| FR-1.4 | **原生目录选择器**：新建项目时用系统对话框选择 work_dir（替代旧版手填路径） | P0 |
| FR-1.5 | **在文件管理器中显示**：对工作目录、成片、素材目录提供"打开所在文件夹"动作（Finder / 资源管理器） | P0 |
| FR-1.6 | **API 密钥安全存储**：优先写入系统钥匙串（macOS Keychain / Windows Credential Manager），不可用时降级为 0600 权限本地文件；界面只掩码回显、永不明文回读 | P0 |
| FR-1.7 | 单实例运行：重复启动时聚焦已有窗口，避免两个进程写同一份数据（Wails v3 的 `SingleInstanceOptions` 内置支持） | P0 |
| FR-1.8 | 关闭窗口时若有任务在跑，弹确认框（"仍有 1 个故事在生成，确定退出？"） | P0 |
| FR-1.9 | 明/暗主题跟随系统，可手动切换 | P1 |
| FR-1.10 | 应用内错误面板：聚合最近 N 条失败事件（含 API 错误码、可复制的诊断信息） | P1 |
| FR-1.11 | 关于页：版本号、构建时间、开源许可、日志目录入口 | P1 |
| FR-1.12 | 崩溃/异常退出后重启，能恢复到上次的项目与故事上下文 | P2 |
| FR-1.13 | **系统托盘**：长任务运行时最小化到托盘，托盘菜单显示当前进度并可快速唤起窗口（v3 内置托盘能力） | P2 |
| FR-1.14 | **独立预览窗口**：成片/分镜大图可开在单独窗口，方便与主界面对照（v3 原生多窗口） | P2 |

### 5.2 M2 编剧 Agent（DeepSeek）— P0

| 编号 | 需求 | 优先级 |
|---|---|---|
| FR-2.1 | 给定主题/脚本，生成结构化 JSON：标题、角色表、分镜列表 | P0 |
| FR-2.2 | 每格字段：`panel_id`、`scene`、`scene_desc_cn`（中文描述，供人审）、`visual_prompt_en`（英文提示词，含风格锚点）、`lines[]{speaker,text}`、`seed?` | P0 |
| FR-2.3 | 旁白总字数按目标时长反推（中文约 4–5 字/秒，含停顿）；总格数 ≈ `ceil(时长/6)` | P0 |
| FR-2.4 | 画面**零文字**：提示词强制附加 `no text, no words, no letters, no watermark`，文字一律交给字幕层 | P0 |
| FR-2.5 | 角色一致性：`characters[].appearance_en` 在每格提示词中逐字复用，不得改写 | P0 |
| FR-2.6 | 已有脚本模式：只做"分镜化"，不改写原文语义 | P1 |
| FR-2.7 | 输出过 Schema + 规则校验，失败把错误清单拼回提示词重试 ≤2 次；仍失败则故事置 `failed` 并展示可编辑的原始输出 | P0 |
| FR-2.8 | **故事板可视化编辑**：用户可逐格修改中文描述/提示词/台词/角色分配/seed，保存后自动失效下游产物 | P0 |
| FR-2.9 | 语气预设（幽默/严肃科普/儿童故事）与质检重编（`deepseek-v4-pro` 打分） | P2 |

### 5.3 M3 画面生成（Seedream 在线）— P0

| 编号 | 需求 | 优先级 |
|---|---|---|
| FR-3.1 | 唯一图像后端 = Seedream（火山方舟），默认档 `doubao-seedream-3-0-t2i-250415`，模型名可在设置页改（为升档 4.0+/5.0 Lite 留口） | P0 |
| FR-3.2 | 统一风格锚点模板（黑白档 / 淡彩档两档），全部分镜复用同一段锚点 | P0 |
| FR-3.3 | 角色一致性：首次出场角色先生成**定妆图**存 `input/<char_id>.png`，后续含该角色的分镜以定妆图为参考图；MVP 角色 ≤2 验证 | P0 |
| FR-3.4 | 尺寸按故事画幅（16:9 / 9:16）一次生成到位，不做二次裁剪 | P0 |
| FR-3.5 | 纯白背景约束；必要时本地做白底校正后处理 | P1 |
| FR-3.6 | 可复现：seed 回写故事板；同参数重试固定 seed，失败自动换 seed，上限 N 次 | P0 |
| FR-3.7 | **单格重生成**：可换 seed、可临时覆盖提示词，只影响该格 | P0 |
| FR-3.8 | **结果缓存**：`sha1(模型 \| 提示词 \| 负向 \| 尺寸 \| seed \| 参考图指纹)` 命中即复用，不重复计费 | P0 |
| FR-3.9 | 健壮性：超时重试（指数退避）、429 排队、401/403 明确提示"Key 无效"；返回 URL 型结果必须立即下载落盘（官方 URL 约 24h 过期） | P0 |
| FR-3.10 | 每次调用写 `usage.jsonl`（模型、张数、估算费用、耗时、时间戳） | P0 |
| FR-3.11 | 批量重生成：勾选多格一次性重跑 | P1 |

### 5.4 M4 配音生成（在线 TTS）— P0

| 编号 | 需求 | 优先级 |
|---|---|---|
| FR-4.1 | 默认引擎 = 火山方舟 `doubao-tts`（Realtime WebSocket，复用 Ark API Key）；Provider 层抽象，设置页可切换引擎 | P0 |
| FR-4.1b | **连接复用**：一条 WebSocket 连接按 `input_text.append → input_text.done → response.audio.delta* → response.audio.done` 顺序合成多句，一次 run 复用一条连接，不逐句重连 | P0 |
| FR-4.1c | 连接健壮性：会话中断/超时自动重连并从未完成的句子续合成；连接失败降级为逐句重建连接 | P0 |
| FR-4.2 | **音色管理**：展示可用音色（预置音色 ID 如 `zh_female_*_moon_bigtts`，或声音复刻得到的自定义音色 ID），可试听；旁白与每个角色各自绑定一个音色 | P0 |
| FR-4.3 | 逐句（按 `lines`）独立合成，单句一个音频文件，失败只重跑该句 | P0 |
| FR-4.4 | 文本预规整：阿拉伯数字转中文读法、单位口语化、特殊符号清洗 | P0 |
| FR-4.5 | 超长句按 `，。！？；：` 二次切分为 ≤40 字片段 | P0 |
| FR-4.6 | 语速 / 音量 / 音高全局可调 + 句级覆盖 | P1 |
| FR-4.7 | 会话配置 `output_audio_format` 与 `output_audio_sample_rate`；音频分片为 base64，拼接后落盘，统一转 24kHz 单声道 wav，时长以 ffprobe 实测为准 | P0 |
| FR-4.8 | **单句重合成** + 应用内试听（波形或进度条 + 播放器） | P0 |
| FR-4.9 | 音频缓存：`sha1(引擎 \| 音色 \| 文本 \| 语速 \| 音量)` 命中即复用 | P0 |
| FR-4.10 | 每次调用写 `usage.jsonl`（字符数、估算费用） | P0 |
| FR-4.11 | **音色复刻**（上传参考音频克隆专属音色）——需另行开通服务商的声音复刻能力，界面需含"仅限本人有权使用的音频"声明 | P1 |
| FR-4.12 | **本地 TTS 兜底通道**：设置页可填一个本地 TTS HTTP 服务地址（用户自建 CosyVoice/F5-TTS server），按约定的请求/响应契约调用 | P1 |
| ~~FR-4.13~~ | ~~用服务商返回的时间戳做字幕对齐~~ —— **已排除**：Ark Realtime 的 doubao-tts 不提供字级/句级时间戳事件，字幕对齐固定走 ffprobe 实测（FR-5.1） | — |

### 5.5 M5 字幕与时间轴 — P0

| 编号 | 需求 | 优先级 |
|---|---|---|
| FR-5.1 | 逐句**实测**音频时长（ffprobe），不用估算 | P0 |
| FR-5.2 | 时间线：片头留白 0.3s；句时长串行累加；每格尾部缓冲 0.35s；回填 `panel.show_start_s/show_duration_s`、`line.start_s` | P0 |
| FR-5.3 | 导出 `subtitle.srt`（可导入外部剪辑）与 `captions.json` | P0 |
| FR-5.4 | 角色行可选前缀"角色名："，旁白无前缀（配置项） | P1 |
| FR-5.5 | 字幕换行按标点，单行 ≤15–20 字 | P1 |
| FR-5.6 | 时间轴可视化：横向轨道展示各格与各句区间，可点击定位试听 | P1 |
| FR-5.7 | 手动微调单句起止时间 | P2 |

### 5.6 M6 合成器（系统 ffmpeg）— P0

| 编号 | 需求 | 优先级 |
|---|---|---|
| FR-6.1 | 输入：分镜 PNG（各自展示时长）+ 字幕时间线 + 逐句音频；输出 H.264 + AAC 的 MP4 | P0 |
| FR-6.2 | 画幅：16:9（默认 1920×1080）/ 9:16（1080×1920），分辨率与帧率可配 | P0 |
| FR-6.3 | **字幕烧录**：由 Go 侧渲染字幕位图叠加层（不依赖 ffmpeg 的 libass/drawtext，避免系统 ffmpeg 编译选项差异）；可开关 | P0 |
| FR-6.4 | 基础动效：每格轻微缩放/位移（Ken Burns 近似）+ 格间淡入淡出 | P1 |
| FR-6.5 | 字幕样式可配：字号、位置、描边、底色条 | P1 |
| FR-6.6 | 合成进度：解析 ffmpeg 输出的 `time=` 换算百分比，实时上报前端 | P0 |
| FR-6.7 | 可取消：中途取消合成，杀掉子进程并清理临时文件 | P0 |
| FR-6.8 | 背景音乐 + 人声 ducking | P2 |
| FR-6.9 | 导出素材包（storyboard.json + panels + audio + srt 打成 zip） | P1 |

### 5.7 M7 任务编排 — P0

| 编号 | 需求 | 优先级 |
|---|---|---|
| FR-7.1 | 五阶段状态机；`image` 与 `audio` 可并行；每阶段可独立触发 | P0 |
| FR-7.2 | **进度事件**推送前端（阶段级 + 逐格 + 逐句 + 合成百分比 + 错误） | P0 |
| FR-7.3 | **断点续跑**：`story.json` 落盘（原子写），进程重启后从首个非 done 阶段重入 | P0 |
| FR-7.4 | **单步重跑**：`{stages:["image"], panels:["p03"]}` / `{stages:["audio"], lines:["p02/0"]}`，重跑后自动失效下游（timing/compose 标记待重算） | P0 |
| FR-7.5 | 并发闸：在线 API 并发可配（默认生图 2、TTS 2）；本地重活（ffmpeg 渲染）串行=1 | P0 |
| FR-7.6 | 失败语义：单格/单句失败不中断整条流水线，故事转 `partial` 并记录逐项错误；用户修复后单步重跑 | P0 |
| FR-7.7 | **任务可取消**：运行中的故事可整体取消（context 取消传播到所有在途 HTTP 请求与子进程） | P0 |
| FR-7.8 | 多故事并行编排（跨项目亦可），同一故事同刻只允许一个 run | P1 |
| FR-7.9 | 全局用量看板：按项目/故事汇总生图张数、TTS 字符数与估算费用；可设预算阈值告警 | P1 |

### 5.8 M8 前端交互 — P0

| 编号 | 需求 | 优先级 |
|---|---|---|
| FR-8.1 | **项目列表页**：卡片式列出项目（名称、故事数、工作目录、更新时间）；新建/重命名/删除 | P0 |
| FR-8.2 | **故事列表页**：项目内故事列表（标题、状态徽标、时长、更新时间）；新建/克隆/删除 | P0 |
| FR-8.3 | **故事工作台**：顶部 5 步标签 + 全局进度条 + 「运行到此步 / 运行全部」按钮 | P0 |
| FR-8.4 | 步骤①：故事板编辑器（逐格卡片，可编辑描述/提示词/台词/角色/seed） | P0 |
| FR-8.5 | 步骤②：分镜网格（缩略图 + 单格重生成 + 查看完整提示词 + 大图预览） | P0 |
| FR-8.6 | 步骤③：配音列表（按格分组的台词行 + 试听 + 单句重合成 + 音色切换） | P0 |
| FR-8.7 | 步骤④：时间轴预览 + SRT 预览/导出 | P0 |
| FR-8.8 | 步骤⑤：成片播放器（支持拖动进度）+ 下载/另存为 + 打开所在文件夹 | P0 |
| FR-8.9 | **设置页**：分组表单（文本/图像/语音/合成/资源），密钥掩码、保存即生效、可重置；含连通性测试按钮（"测试 DeepSeek"/"测试 Seedream"/"测试 TTS"） | P0 |
| FR-8.10 | 状态徽标与空状态、加载骨架、错误重试入口 | P1 |
| FR-8.11 | 中文界面；文案与错误信息中文化（保留英文错误码便于检索） | P0 |

### 5.9 M9 打包与分发 — P0

| 编号 | 需求 | 优先级 |
|---|---|---|
| FR-9.1 | **macOS**：产出 universal `.app`（Apple Silicon + Intel 单包），封装为带背景图的 `.dmg`（`wails3 task darwin:package:universal` / `darwin:package:dmg`） | P0 |
| FR-9.2 | **Windows**：产出 `.exe` 与 NSIS 安装包（`wails3 package GOOS=windows`），覆盖 amd64 与 arm64；安装器自带 WebView2 bootstrapper，缺运行时时联网下载 | P0 |
| FR-9.3 | 应用图标、应用名、版本号、版权信息在双平台正确显示 | P0 |
| FR-9.4 | 首次运行不需要任何命令行操作（ffmpeg 除外，且有引导） | P0 |
| FR-9.5 | 安装包体积目标 ≤ 40MB（不含 ffmpeg） | P1 |
| FR-9.6 | CI 双平台矩阵构建产物（macOS runner 出 mac 包、Windows runner 出 win 包）。v3 虽支持借 Docker 交叉编译 macOS，但 **DMG 必须在 macOS 上生成**，且交叉编译产物未签名，故仍用双 runner | P1 |
| FR-9.6b | **CI 与本地锁定同一个 wails3 beta 版本号**，不用 `@latest`；升级 beta 走独立分支验证 | P0 |
| FR-9.7 | 代码签名与公证：macOS Developer ID 签名 + notarytool 公证；Windows 代码签名证书。**未签名时**必须在 README/首启页说明绕过方式（macOS 右键打开 / 移除 quarantine 属性；Windows SmartScreen"仍要运行"） | P1 |
| FR-9.8 | 自动更新（检查新版本并提示） | P2 |

---

## 6. 非功能需求（NFR）

### 6.1 性能预算

本机不再承担任何模型推理，耗时集中在**网络往返**与**ffmpeg 编码**。

| 环节 | 通道 | 预算 | 备注 |
|---|---|---|---|
| 编剧 | DeepSeek API | 10–40 s/故事 | 含校验重试 |
| 单格生图 | Seedream API | 5–20 s/张 | 并发 2 |
| 单句配音 | 在线 TTS | 1–3 s/句 | 并发 2 |
| 时长实测 | ffprobe | <100 ms/句 | — |
| 合成 60s / 720p | 系统 ffmpeg | ≤ 90 s | 单遍 filter_complex |
| **端到端 60s 视频（10–12 格 / 约 20 句）** | — | **≤ 3 min（目标）/ 5 min（上限）** | 旧版为 10–15 min |
| 客户端冷启动 | — | ≤ 2 s 出窗口 | — |
| 内存占用 | — | 常驻 ≤ 300 MB | 无模型驻留 |

### 6.2 兼容性

| 平台 | 支持范围 | 依赖 |
|---|---|---|
| macOS | 部署目标 10.13+；实测覆盖 12/13/14/15 | 内置 WebKit；ffmpeg 需用户安装 |
| Windows | Windows 10 1803+ / Windows 11 | WebView2 运行时（多数已内置，否则安装器引导下载）；ffmpeg 需用户安装 |
| 架构 | macOS arm64 + amd64（universal 单包）；Windows amd64 + **arm64**（v3 原生支持） | — |
| 开发/构建机 | **Go 1.25+**；macOS 打包机需 Xcode 命令行工具，Windows 打包机需 NSIS | Wails v3 Beta 的硬性要求 |

### 6.3 可用性 / 稳定性

- 任何单点失败（单格、单句）不得中断整条流水线；故事进入 `partial` 并可精确修复；
- 所有网络调用有超时与指数退避重试；离线时给出"当前无网络"而非泛化错误；
- 状态文件原子写（临时文件 + rename），进程被强杀不损坏 `story.json`；
- 应用日志滚动落盘（含请求耗时与错误码，**不记录提示词全文与密钥**），设置页可一键打开日志目录。

### 6.4 成本

| 成本项 | 计费方式 | 60s 视频量级 |
|---|---|---|
| DeepSeek | 按 token | <1 万 tokens，可忽略 |
| Seedream 生图 | 按张 | 12–20 张（含重试与定妆图） |
| 在线 TTS | 按字符 | 约 300–500 字符 |
| 本机合成 | 电费 | 免费 |

要求：**用量与估算费用对用户可见**（故事级明细 + 项目级汇总），命中缓存不重复计费。

### 6.5 安全与合规

- 密钥存系统钥匙串（FR-1.6），不进日志、不进 `project.json`/`story.json`、不随素材包导出；
- 提示词与台词会上传云端：新建故事页与生图页显著提示"请勿包含隐私/机密内容"；
- 音色复刻仅限用户有权使用的音频，界面声明；
- 产物仅本地留存，客户端不做任何遥测上报（如需匿名统计，必须默认关闭并可见开关）。

### 6.6 可维护性

- Provider 接口化（Text / Image / TTS / Composer），换服务商不动上层；
- 磁盘 JSON 带 `version` 字段，向后兼容，且**与旧项目 `whiteboard-video` 的布局保持一致**，旧数据可直接打开（D5）；
- Go 侧核心逻辑（时间轴、断句、缓存键、状态机）必须有单元测试。

---

## 7. 数据模型与目录约定

### 7.1 实体（沿用旧版两级模型）

```
Project（一级 · 漫画分组；登记于 <appdata>/registry.json）
 ├── project_id / name / description / work_dir / created_at / updated_at
 └── stories[]
      Story（二级 · 视频工作单元）
       ├── project_id / story_id / title / topic / script
       ├── status: draft → storyboard_ready → images_done → audio_done
       │           → timing_ready → compositing → done | partial | failed
       ├── stages{ storyboard|image|audio|timing|compose : pending|running|done|skipped|failed }
       ├── storyboard{ version, title, duration_target_s, aspect_ratio, style,
       │               characters[]{ id,name,appearance_cn,appearance_en,voice_id,image_ref },
       │               panels[]{ panel_id, scene, scene_desc_cn, visual_prompt_en,
       │                         negative_prompt, seed, image_file, show_start_s,
       │                         show_duration_s,
       │                         lines[]{ speaker, text, audio_file, duration_s, start_s } } }
       ├── usage[] / error / created_at / updated_at
```

> 与旧版差异：`Character.voice_ref`（本地 wav 路径）改为 `voice_id`（在线音色标识），保留 `voice_ref` 字段供本地 TTS 通道与旧数据兼容；`Panel.image_backend` 恒为 `seedream`。

### 7.2 磁盘布局

```
<应用数据目录>/                      # macOS: ~/Library/Application Support/HuabenFactory
 ├── registry.json                   # project_id → work_dir 登记        # Windows: %APPDATA%/HuabenFactory
 ├── settings.json                   # 非密钥配置（密钥在钥匙串）
 ├── cache/{image,audio}/            # 内容寻址缓存
 └── logs/app.log

<work_dir>/                          # 用户自选；留空则用 <应用数据目录>/projects/<project_id>/
 ├── project.json
 └── stories/<story_id>/
      ├── story.json                 # 权威状态（原子写）
      ├── storyboard.json
      ├── panels/p01.png ...
      ├── audio/<speaker>_p01_1.wav ...
      ├── input/<char_id>.png        # 角色定妆图 / 用户上传参考图
      ├── captions.json  subtitle.srt
      ├── output/project.mp4
      └── usage.jsonl
```

### 7.3 Provider 接口（契约层）

```go
type TextProvider interface {   // DeepSeek
    GenerateStoryboard(ctx context.Context, in StoryboardInput) (*Storyboard, *Usage, error)
}
type ImageProvider interface {  // Seedream
    GeneratePanel(ctx context.Context, req PanelRequest) (*PanelResult, error)
}
type TTSProvider interface {    // 火山语音 / local_http
    ListVoices(ctx context.Context) ([]Voice, error)
    Synthesize(ctx context.Context, req SpeechRequest) (*SpeechResult, error)
}
type Composer interface {       // ffmpeg
    Compose(ctx context.Context, story *Story, dir string, onProgress func(float64)) (*ComposeResult, error)
}
```

---

## 8. 验收标准（MVP）

1. **安装即用**：在一台未装 Python/Node/模型的干净 mac 与干净 Windows 上，安装包双击安装 → 启动 → 按引导装好 ffmpeg 并填入密钥 → 无需任何命令行即可完成一次端到端生成。
2. **端到端**：新建项目（原生对话框选目录）→ 新建故事（"用白板漫画讲光合作用"，60s）→ 一键运行 → 产出 ≥6 格白板风分镜 + 旁白 + ≥1 角色对白的 MP4，**总耗时 ≤ 5 min**。
3. **断点续跑**：运行到 `image` 阶段强杀进程 → 重启客户端 → 该故事状态正确恢复，续跑不重复生成已完成的分镜（缓存命中显示为 `skipped`）。
4. **单步重跑**：单格重生成只改该格图片；单句重合成只改该句音频；两者都会把 `timing`/`compose` 标记为待重算，且不影响其它产物。
5. **风格与画面**：≥80% 分镜无明显风格漂移（3 人主观评审）；画面内无乱码文字。
6. **语音**：同一角色全片音色一致；旁白与角色可区分；中文可懂率（人工听写）≥95%。
7. **字幕**：字幕与音频偏差 ≤200 ms；导出的 SRT 可被剪映/PR 正确导入。
8. **费用可见**：故事页展示本次生图张数、TTS 字符数与估算费用；重复参数命中缓存不产生新调用。
9. **依赖缺失体验**：卸载 ffmpeg 后启动，应用不崩溃；前四步全部可用，仅第⑤步给出明确的安装引导。
10. **打包**：CI 或本地构建产出 macOS `.dmg`（arm64+amd64 覆盖）与 Windows NSIS 安装包，安装包 ≤40MB，在目标系统上可正常安装、启动、卸载。

---

## 9. 里程碑

| 阶段 | 范围 | 产出 |
|---|---|---|
| **M0 文档定稿** | 本 PRD + 技术方案 + 迁移映射评审，开放问题关闭 | 文档 v1.0 |
| **M1 骨架打通** | `wails3 init -t vue` 起工程并锁定 beta 版本、6 个 Service 的门面与绑定生成、Vue 路由与页面壳、Go 数据模型与 ProjectStore（读写与旧版兼容）、事件通道联调、fake Provider 全链路跑通 | 可点击的空壳客户端 + fake 端到端 |
| **M2 在线能力接入** | DeepSeek 编剧（含 Schema 自愈）、Seedream 生图（含定妆图/缓存/计费）、火山 TTS（含音色列表/试听） | 真实素材可生成 |
| **M3 合成与时间轴** | ffprobe 时长、时间线、SRT/captions、Go 字幕帧渲染、ffmpeg 单遍合成 + 进度 + 取消 | 端到端出片 |
| **M4 体验完善** | 5 步向导全功能、单步重跑、设置页与连通性测试、密钥钥匙串、错误面板、用量看板 | 达成验收 1–9 |
| **M5 打包发布** | 图标与元信息、双平台构建脚本、NSIS/DMG、签名公证、安装文档 | 达成验收 10，v1.0 发布 |

---

## 10. 风险清单

| # | 风险 | 等级 | 应对 |
|---|---|---|---|
| R1 | Seedream 对"白板手绘漫画"风格遵循度不足、跨格风格漂移 | 高 | 统一风格锚点 + 定妆图参考 + 固定 seed；MVP 角色 ≤2 |
| R2 | 多角色形象一致性受 API 参考图能力限制 | 高 | 定妆图 + 图生图复用；能力不足时退化为"强文字约束 + 固定 seed"并在 UI 说明局限 |
| R3 | **系统 ffmpeg 缺失或版本/编译选项差异**（无 libass、无 drawtext、编码器缺失） | 高 | 字幕由 Go 侧渲染成位图叠加（不依赖 libass）；启动自检探测可用编码器；给出明确安装引导与手动指定路径 |
| R4 | **TTS 走 WebSocket 事件协议**（形态 B），比单次 HTTP 复杂：需处理会话建立、事件收发、分片拼接、连接中断重连、并发连接管理 | 中 | 封装在 `provider/tts/ark_realtime.go` 内部，对上层仍是一次 `Synthesize()` 调用；M2 先做最小连通性 spike（连上→合成一句→落盘）再接流水线；同时实现 `openspeech_v3` HTTP 后端作为同接口的备选（见 Q1） |
| R5 | 在线 TTS 音色列表/复刻能力随服务商变动 | 中 | Provider 抽象 + 音色列表动态拉取；预留 `local_http` 通道 |
| R6 | macOS 未签名导致 Gatekeeper 拦截、Windows SmartScreen 警告 | 中 | 优先申请签名证书；未签名版本在下载页与首启页给出绕过说明 |
| R7 | Wails 在特定系统上的 WebView 兼容问题（Windows 缺 WebView2、macOS WebKit 差异） | 中 | 安装器自带 WebView2 bootstrapper；前端避免使用过新的 Web API，Vite 构建目标降级 |
| R11 | **依赖 Wails v3 Beta**：官方声明桌面 API 已稳定且有生产案例，但仍是预发布软件，beta 约 1–2 天一版，可能出现回归缺陷或小幅调整 | 中高 | ①锁定具体 beta 版本号（FR-9.6b），不用 `@latest`；②升级走独立分支 + 干净机回归；③业务逻辑（pipeline/provider/store）不 import Wails，万一需要退回 v2 或换外壳，受影响的只有 `internal/services` 与 `main.go` 这一薄层；④持续关注官方 Changelog 与 v3.0 正式版节奏 |
| R8 | 网络中断 / 限流 / 欠费导致中途失败或费用失控 | 中 | 指数退避 + 429 排队 + 断点暂停 + 预算阈值告警 |
| R9 | 从 Python 移植到 Go 出现行为漂移（时间轴、断句、缓存键） | 中 | 这几处按旧实现逐行对齐并写单元测试，用同一份输入比对新旧输出 |
| R10 | 合规：提示词上云、音色克隆授权 | 中 | 界面声明 + 隐私提示 + 产物只本地留存 |

---

## 11. 开放问题

| # | 问题 | 影响 | 建议默认 |
|---|---|---|---|
| Q1 | ~~火山语音合成的接入形态与凭据组织~~ → **✅ 已关闭：选形态 B（火山方舟 Realtime API，`model=doubao-tts`），复用 Seedream 的 Ark API Key，配置页只需一份凭据**。备选形态 C（`POST openspeech.bytedance.com/api/v3/tts/unidirectional`，纯 HTTP，凭据为 App ID + Access Token + Resource Id）作为同接口的第二后端保留 | — | 已确认 |
| Q2 | 音色复刻（clone）是否进 v1.0？需另行开通服务并有训练流程 | M4 排期 | v1.0 只做预置音色，复刻列为 P1 |
| Q3 | 是否需要"每格入场动效 + 转场"，还是纯静帧切换即可 | M6 复杂度 | 做轻微缩放 + 淡入淡出，不做复杂转场 |
| Q4 | UI 组件库选型（Naive UI / Element Plus / 纯自研样式） | M8 开发效率与观感 | Naive UI（主题切换与体积占优），沿用旧项目 `design/` 的视觉稿 |
| Q5 | 是否需要自动更新通道 | 分发运维 | v1.0 不做，仅"关于页显示版本 + 手动下载" |
| Q6 | 是否申请 Apple Developer / Windows 代码签名证书（有年费） | 分发体验 | 建议申请；未申请则发布未签名版并提供绕过说明 |
| Q7 | 是否保留 CLI（无界面批量跑） | 范围 | v1.0 不做；Go 侧核心逻辑与 UI 解耦，后续加 CLI 成本低 |
| Q8 | 旧项目历史数据是否需要一键导入 | 迁移 | 磁盘格式兼容即可（D5），额外提供"添加已有项目目录"入口 |
| Q9 | v3 正式版发布前是否发布 v1.0？还是等 v3.0 stable 再发正式版 | 发版节奏 | 建议：功能达标即发 v1.0（标注基于 Wails v3 Beta），v3 转正后跟进一个维护版本 |
| Q10 | 是否启用 v3 的托盘/多窗口能力（FR-1.13/1.14） | 范围 | v1.0 先不做，作为 v1.1 体验增强项 |

---

## 附录 A：参考

- 旧项目：`../whiteboard-video`（PRD v0.5 / 技术方案 v0.2）
- Wails v3（Beta）文档：<https://v3.wails.io/> · 安装：<https://v3.wails.io/getting-started/installation/> · v2→v3 迁移：<https://v3.wails.io/migration/v2-to-v3/>
- Wails 仓库与 Release（beta 版本号来源）：<https://github.com/wailsapp/wails/releases>
- Vue 3：<https://vuejs.org/>
- DeepSeek API：<https://api-docs.deepseek.com/zh-cn/>
- 火山引擎方舟（Seedream 生图）：<https://www.volcengine.com/product/ark>
- **火山方舟 Realtime API（doubao-tts，本项目配音默认通道）：<https://docs.volcengine.com/docs/6893/1527770>**
- 大模型语音合成 API（openspeech，备选通道 openspeech_v3）：<https://docs.volcengine.com/docs/6561/1257584>
- 火山引擎语音技术（声音复刻）：<https://www.volcengine.com/product/voice-tech>
- FFmpeg：<https://ffmpeg.org/>
