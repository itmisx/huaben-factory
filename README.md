# 话本工厂 Huaben Factory

从「一句话主题」自动生成**白板手绘漫画风格分镜视频**的桌面客户端。

```
主题/脚本 → 编剧(DeepSeek) → 分镜 → 生图(Seedream) → 配音(在线 TTS)
         → 字幕时间轴 → 合成(ffmpeg) → MP4
```

重构自 `../whiteboard-video`（Python + React 本地 Web 服务），改为 **Wails v3 (Go) + Vue 3** 单体桌面应用，
打包为 macOS `.dmg` 与 Windows NSIS 安装包。

## 现状

🚧 **M1 骨架搭建中** —— Wails v3 工程已初始化并可构建运行（`bin/huaben-factory`）。

已完成：
- `wails3 init -t vue` 起工程，锁定 `v3.0.0-beta.16`
- 应用元信息（名称/Bundle ID/版本/版权）在 `build/config.yml` 与各平台文件中同步一致
- 移除移动端（`build/ios`、`build/android` 及 Taskfile 引用）——本项目只做桌面端
- `main.go`：应用与窗口选项、单实例锁（FR-1.7）、版本注入
- `wails3 build` 通过，二进制 9.1MB，启动冒烟正常

进行中：6 个 Service 门面、数据模型与 ProjectStore、事件总线、fake Provider 全链路。

| 文档 | 内容 |
|---|---|
| [`docs/requirements.md`](docs/requirements.md) | 需求文档 PRD v1.0：重构定性、功能需求 FR、非功能需求、验收标准、里程碑、风险与开放问题 |
| [`docs/technical-design.md`](docs/technical-design.md) | 技术方案 v1.0：架构分层、Wails 通信模型、Go 包设计、ffmpeg 合成方案、打包分发、测试策略 |
| [`docs/migration.md`](docs/migration.md) | 重构迁移映射：旧项目逐文件的移植 / 重写 / 删除判定与数据兼容性 |

## 关键决策

| # | 决策 |
|---|---|
| D1 | 客户端框架 = **Wails v3 Beta + Vue 3 + TypeScript**（单 Go 二进制，原生 WebView，不带 Chromium）；锁定 `v3.0.0-beta.16` |
| D2 | 图像 = **仅在线 Seedream（火山方舟）**，删除本地 SDXL |
| D3 | 语音 = **在线为主（火山方舟 `doubao-tts`，Realtime WebSocket，复用 Seedream 的 Ark Key）**，Provider 层预留 HTTP 备选后端与自建本地 TTS 服务 |
| D4 | 合成 = **调用系统 ffmpeg**，删除 Remotion；不打包 ffmpeg，启动自检 + 缺失引导 |
| D5 | 磁盘数据格式与旧项目保持兼容，历史产物可直接打开 |
| D6 | 通信 = Wails v3 Service 绑定（替代 REST）+ `app.Event`（替代 SSE）+ Service Route（替代静态文件端点） |

## 运行环境

| 项 | 要求 |
|---|---|
| macOS | 部署目标 10.13+（arm64 / amd64 universal 单包） |
| Windows | 10 1803+ / 11（amd64 / arm64），需 WebView2 运行时（安装器自动引导） |
| 开发/构建 | Go 1.25+、`wails3` CLI、Node；mac 打包机需 Xcode CLT，win 打包机需 NSIS |
| 外部依赖 | `ffmpeg` / `ffprobe`（用户自行安装：`brew install ffmpeg` / `winget install Gyan.FFmpeg`） |
| API 凭据 | DeepSeek API Key + **火山方舟 API Key（生图与配音共用一份）** |

## 构建与分发

```bash
make build              # 当前平台可执行文件 → bin/
make package            # 当前平台分发件（macOS .app）
make build-windows      # 在 macOS 上交叉编译 Windows x64 exe
make package-windows    # 交叉编译并打成 NSIS 安装器
```

Windows 的两条在 macOS 上可直接跑：Wails v3 的 Windows 层是纯 Go（w32 syscall，
不需要 CGO），走 `go build` 原生交叉编译，不必起 Docker；安装器由 `makensis`
生成（`brew install makensis`），脚本自带 WebView2 引导。

`ARCH=amd64` 已固化在 Makefile 里——`wails3` 默认跟随宿主架构，在 Apple Silicon
上不带参数会悄悄产出 Windows ARM64 的包，能装但绝大多数用户跑不起来。

> 交叉编译只保证链接通过。WebView2 初始化、路径分隔符、凭据从 macOS 钥匙串
> 换成 wincred，这些真实行为在 macOS 上验证不了，发版前须在真 Windows 上跑一遍。

### 分发件目前未签名

签名任务已接好（`darwin:sign`、`darwin:sign:notarize`、`windows:sign`、
`windows:sign:installer`），缺的是证书本身，两个平台都需要付费获取：

| 平台 | 证书 | 大致成本 |
|---|---|---|
| macOS | Developer ID Application（Apple Developer Program，公证同一资格） | $99/年 |
| Windows | Authenticode OV / EV。2023-06 起私钥须存于 FIPS 140-2 L2 硬件或云 HSM | OV $200–400/年（SmartScreen 需累积信誉）；EV $400–700/年（立即通过） |

在此之前，**首次打开需要用户手动放行一次**，装完即可，后续正常：

- **macOS**：双击提示「无法验证开发者」→ 打开「系统设置 → 隐私与安全性」，
  在页面下方找到该应用，点「仍要打开」。
  （macOS 15 起已移除「右键 → 打开」这条老路径，只能走系统设置。）
- **Windows**：SmartScreen 弹出「已保护你的电脑」→ 点「更多信息」→「仍要运行」。

自签名证书对分发没有意义：用户看到的警告一样甚至更糟，除非手动把根证书装进
信任库。真要签，建议先签 macOS——Gatekeeper 的拦截更硬，$99 换来「双击就能开」；
Windows 即便买了 OV，SmartScreen 仍要熬信誉期。

## 下一步

按 PRD §9 里程碑推进：**M0 文档评审 → M1 骨架打通 → M2 在线能力 → M3 合成 → M4 体验 → M5 打包发布**。

M1 起手：

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0-beta.16   # 锁版本，勿用 @latest
wails3 doctor
wails3 init -n huaben-factory -t vue      # Vue 模板默认 TypeScript
wails3 dev
```
