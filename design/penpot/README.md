# Penpot 设计稿生成脚本

设计稿不是手绘的，是**脚本生成**的：所有画板由这里的 JS 通过 Penpot Plugin API 绘制。
改设计 = 改脚本 + 重跑，而不是在 Penpot 里拖拽——这样设计与规范始终同源，也便于 diff。

## 前置条件

1. Penpot 中打开目标文件，启动 **Penpot MCP 插件**并连接（插件会在 `localhost:4401` 起 MCP server）
2. 本机 Python 3（只用标准库，无需装包）

验证连通：

```bash
cd design/penpot
python3 -c "import sys;sys.path.insert(0,'tools');from mcp import init,call;init();print(call('execute_code',{'code':'return penpot.currentPage.name;'}))"
```

## 运行顺序

**公共库必须先跑，且每次插件重载后都要重跑**（插件重载会清空 `storage`）：

```bash
cd design/penpot
python3 tools/run.py lib/00_tokens.js       # 设计令牌 + 绘制原语（rect/txt/badge/btn/field/board）
python3 tools/run.py lib/01_shell.js        # 应用外壳：层级侧栏 + 顶栏
python3 tools/run.py lib/02_workbench.js    # 工作台外壳：步骤条 + 底部状态栏
```

然后按需重建画板（每个脚本会先删同名旧画板，可重复执行）：

```bash
python3 tools/run.py boards/07_storyboard.js
```

**画板脚本必须在其所属页面为当前活动页时运行**——Penpot 不允许修改非活动页。切页：

```bash
python3 -c "import sys;sys.path.insert(0,'tools');from mcp import init,call;init();\
call('execute_code',{'code':'penpot.openPage(penpotUtils.getPageByName(\"3 · 故事工作台\"));'})"
```

切页是**异步**的，之后要轮询 `penpot.currentPage.name` 确认再继续，否则画板会建到错误的页上。

导出自查：

```bash
python3 tools/exp.py <shapeId> out.png
```

## 页面与画板对照

| 页 | 画板 | 脚本 |
|---|---|---|
| 1 · 设计系统 | 00 · 设计系统 | `boards/00_design_system.js` |
| 2 · 入口与导航 | 01 · 首启配置向导 | `boards/01_setup_wizard.js` |
| | 02 · 项目列表 | `boards/02_projects.js` |
| | 02b · 项目 · 新建 / 编辑 / 删除 | `boards/02b_project_dialogs.js` |
| | 03 · 故事列表 | `boards/03_stories.js` |
| | 03b · 故事 · 新建 / 基本信息 / 删除 | `boards/03b_story_dialogs.js` |
| | 04 · 应用设置 | `boards/04_settings.js` |
| | 05 · 降级与空态 | `boards/05_degraded_empty.js` |
| 3 · 故事工作台 | 06 · 工作台 · 基本信息 | `boards/06_basic_info.js` |
| | 07 · 工作台 ① 剧本分镜 | `boards/07_storyboard.js` |
| | 08 · 工作台 ② 分镜画面 | `boards/08_panels.js` |
| | 09 · 工作台 ③ 语音合成 | `boards/09_speech.js` |
| | 10 · 工作台 ④ 字幕时间轴 | `boards/10_timeline.js` |
| | 11 · 工作台 ⑤ 成片导出 | `boards/11_export.js` |
| | 12 · 弹层与运行态规范 | `boards/12_modals.js` |

画板尺寸统一 1280×840（= 客户端默认窗口），页内按 3 列网格排布，间距 140。

离线可看的截图见 [`../screens/`](../screens/)。

## 踩过的坑

按遇到的顺序记录，都是真实撞过的：

| 现象 | 原因与对策 |
|---|---|
| `execute_code` / `export_shape` 报 timeout，**且插件连接一并断掉** | 服务端有 30 秒超时。图元过多的脚本会触发。**超时不代表失败——服务端往往已执行完**，重连后先核对画板再决定是否重跑。对策：一个脚本只画一屏，单屏图元控制在 ~220 以内 |
| `Value not valid. Code: :appendChild-child` | `penpot.createText('')` 对空串返回 `null`，随后 `appendChild(null)` 报错。`lib/00_tokens.js` 的 `txt()` 已加空串防护 |
| `Possible HTML comment rejected (SES_HTML_COMMENT_REJECTED)` | SES 沙箱把源码里的 `-->` 当 HTML 注释终止符。SRT 时间码要拆成 `'--'+'>'` |
| `Value not valid: -0.3. Code: :letterSpacing` | 字距不接受负值，只能 ≥ 0 |
| `Invalid or unexpected token` 但代码看着没问题 | 混入了零宽空格等不可见字符。先 `grep -P '\x{200B}'` 排查 |
| 画板建到了错误的页 | `openPage` 是异步的，切页后未确认就执行。必须轮询 `penpot.currentPage.name` |
| 跨页移动图形失败 | Penpot 只允许修改当前活动页。要"移动"只能切到目标页重新绘制 |
| `storage` 里的库函数消失 | 插件重载会清空 `storage`。重连后先重跑三个 lib |
| 手算中英混排字宽导致元素错位 | 一行内的多段文本尽量合成**单个文本对象**，把间距交给字体，别自己排 |

## 约定

- **只有 `internal/services` 会被 Bind** 这类实现约束写在 `docs/technical-design.md`，本目录只管视觉与交互
- 画板名 = 文件名编号，改名要两处同步
- 脚本里的示例数据（项目/故事/分镜）需**自洽**：侧栏故事数、剧集统计、列表行数、页脚汇总必须对得上，否则看设计稿的人会以为存在未写明的聚合规则
