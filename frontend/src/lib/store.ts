// 应用级状态。刻意不引 vue-router：屏幕数量有限，一个 nav 对象比路由表更直白，
// 且桌面端没有 URL 可分享，路由带来的收益基本为零。
import { computed, reactive, ref } from 'vue'
import { Events, System } from '@wailsio/runtime'
import { ConfigService, ProjectService, SystemService } from '../../bindings/huaben-factory/internal/services'
import type { ProjectView } from '../../bindings/huaben-factory/internal/services/models'
import type { AppInfo } from '../../bindings/huaben-factory/internal/services/models'
import type { Info as FfmpegInfo } from '../../bindings/huaben-factory/internal/ffbin/models'
import type { StoryDefaults } from '../../bindings/huaben-factory/internal/config/models'
import type { StoryStatus } from '../../bindings/huaben-factory/internal/model/models'

export type View = 'projects' | 'stories' | 'workbench' | 'settings'

export const nav = reactive({
  view: 'projects' as View,
  projectId: '',
  storyId: '',
})

export const projects = ref<ProjectView[]>([])
export const ffmpeg = ref<FfmpegInfo | null>(null)
export const appInfo = ref<AppInfo | null>(null)

/**
 * Windows 下窗口无边框，三个窗口按钮要由前端自绘。
 *
 * 读 platform 而不是 appInfo.os：detectPlatform 的后备路径拿不到 AppInfo，
 * 只落得下 data-os。两处若用不同判据，后备一旦生效就会「样式是 Windows、
 * 按钮却没渲染」——恰好是最不该出岔子的那一种。
 */
export const platform = ref('')
export const isWindows = computed(() => platform.value === 'windows')

// 新建故事的预置参数，来自设置页「基础」组。
// 表单不再写死初值——写死的话，用户在设置里改了画幅，新建对话框还是显示旧的。
export const storyDefaults = ref<StoryDefaults>({
  aspectRatio: '16:9', style: 'whiteboard_color', durationS: 60,
})

/** 设置页保存后调用，让新建对话框立刻用上新默认值。 */
export async function refreshStoryDefaults() {
  const d = await attempt(() => ConfigService.StoryDefaults())
  if (d) storyDefaults.value = d
}
export const expanded = reactive<Record<string, boolean>>({})

export function project(id: string): ProjectView | undefined {
  return projects.value.find((p) => p.projectId === id)
}

export function currentProject(): ProjectView | undefined {
  return project(nav.projectId)
}

// ── 导航 ──────────────────────────────────────────────

export function goProjects() {
  nav.view = 'projects'
  nav.projectId = ''
  nav.storyId = ''
}

/**
 * goStories 默认不动展开态：侧栏的一级条目「整行即开合」，导航若顺手强制展开，
 * 折叠这一半动作就永远生效不了。需要展开的调用方（项目卡片）显式传 expand。
 */
export function goStories(projectId: string, expand = false) {
  nav.view = 'stories'
  nav.projectId = projectId
  nav.storyId = ''
  if (expand) expanded[projectId] = true
}

/**
 * toggleProject 是侧栏一级条目的整行动作：开合 + 把内容区切到该项目。
 * 放在 store 而非组件里，是因为它同时改导航与展开态，两者都是这里的状态。
 */
export function toggleProject(projectId: string) {
  const next = !expanded[projectId]
  goStories(projectId) // 不传 expand，让开合以本次点击为准
  expanded[projectId] = next
}

export function goWorkbench(projectId: string, storyId: string) {
  nav.view = 'workbench'
  nav.projectId = projectId
  nav.storyId = storyId
  expanded[projectId] = true // 必须展开：否则选中的那一话在树里看不见
}

export function goSettings() {
  nav.view = 'settings'
}

// ── 提示条 ────────────────────────────────────────────
// 后端错误统一是 AppError，Wails 把它 reject 过来时已是 {code, message}。
// 这里只取 message：code 供需要分流的调用方自己读。

export type ToastAction = { label: string; run: () => void }
export type Toast = { id: number; kind: 'err' | 'ok'; text: string; action?: ToastAction }
export const toasts = ref<Toast[]>([])
let toastSeq = 0

export function dismissToast(id: number) {
  toasts.value = toasts.value.filter((t) => t.id !== id)
}

export function toast(text: string, kind: 'err' | 'ok' = 'err', action?: ToastAction) {
  const id = ++toastSeq
  toasts.value.push({ id, kind, text, action })
  // 带动作的提示不自动消失：一闪而过的「去设置」等于没有
  if (action) return
  setTimeout(() => dismissToast(id), kind === 'err' ? 6000 : 3000)
}

/**
 * 把后端错误码翻成「该怎么办」，而不只是「哪里错了」。
 * 错误码是契约的一部分（internal/model/errors.go），前端据此分流。
 */
export function actionFor(code: string): ToastAction | undefined {
  switch (code) {
    case 'DEEPSEEK_KEY_INVALID':
    case 'ARK_KEY_INVALID':
    case 'TTS_AUTH_FAILED':
    case 'FFMPEG_MISSING':
      return { label: '去应用设置', run: goSettings }
    default:
      // 欠费、限流、内容审核拒绝等：应用内没有可执行的下一步，
      // 报错文案本身已说明该做什么，硬塞一个按钮反而误导
      return undefined
  }
}

/** attempt 的报错版本：带上可执行的动作。 */
export function toastError(e: unknown) {
  toast(errText(e), 'err', actionFor(errCode(e)))
}

export function errText(e: unknown): string {
  if (e && typeof e === 'object') {
    const o = e as Record<string, unknown>
    if (typeof o.message === 'string' && o.message) {
      // 附上底层原因。概括性的 message 说不清问题——「写入 story.json 失败」
      // 与「写入 story.json 失败（… Access is denied.）」的排查成本差一个量级。
      const cause = (o.detail as Record<string, unknown> | undefined)?.cause
      return typeof cause === 'string' && cause ? `${o.message}（${cause}）` : o.message
    }
  }
  return String(e)
}

export function errCode(e: unknown): string {
  if (e && typeof e === 'object') {
    const o = e as Record<string, unknown>
    if (typeof o.code === 'string') return o.code
  }
  return ''
}

/** 把一次会失败的后端调用包起来：失败弹提示并返回 null，调用方只需判空。 */
export async function attempt<T>(fn: () => Promise<T>): Promise<T | null> {
  try {
    return await fn()
  } catch (e) {
    toastError(e)
    return null
  }
}

// ── 数据 ──────────────────────────────────────────────

export async function refreshProjects() {
  const list = await attempt(() => ProjectService.List())
  if (list !== null) projects.value = list ?? []
}

/** 局部刷新一个项目，避免整表重拉导致侧栏闪动。 */
export async function refreshProject(projectId: string) {
  const p = await attempt(() => ProjectService.Get(projectId))
  if (!p) return
  const i = projects.value.findIndex((x) => x.projectId === projectId)
  if (i >= 0) projects.value[i] = p
  else projects.value.push(p)
}

/**
 * 标记宿主平台，供 CSS 分流。
 *
 * mac 与 windows 都合并了系统标题栏，但合并方式不同，样式也就不能共用一个标记：
 * macOS 是 MacTitleBarHiddenInset，系统仍画红黄绿三个按钮，我们只在左上角让位；
 * Windows 是 Frameless，整个边框都没了，三个按钮得自己画在右上角
 * （见 WindowControls.vue）。其余平台仍是原生标题栏，不让任何位。
 *
 * 判据取自后端的 AppInfo().os（即 runtime.GOOS），而不是运行时的
 * System.IsMac()：后者读的是 window._wails.environment，注入时机不保证早于
 * 这里，拿不到时**不报错、直接返回 false**，于是空带静默地不生效——
 * 三个窗口按钮就压在品牌标上。这类「失败了却装作正常」最难查。
 */
function markPlatform(os: string) {
  platform.value = os === 'darwin' ? 'mac' : os === 'windows' ? 'windows' : 'other'
  document.documentElement.dataset.os = platform.value
}

/**
 * 判定平台，并且必须成功。
 *
 * Windows 上窗口是无边框的（main.go 的 Frameless），三个窗口按钮全靠这里判对了
 * 才会渲染。判错或判不出来的后果不是「样式差一点」，而是**窗口没有关闭按钮**——
 * 用户只能 Alt+F4 或去任务管理器。所以：
 *
 *  1. 它排在 bootstrap 的第一步。原先排在 FfmpegStatus() 之后，而那一步没有兜底，
 *     ffmpeg 探测一抛异常，后面整串都不会执行。
 *  2. 它自己带后备。首选后端的 AppInfo()（即 runtime.GOOS，权威且与编译期的
 *     Frameless 同源）；这一路走不通再退到运行时的 System.IsWindows()。
 *     后者读 window._wails.environment，注入时机不保证，拿不到时会静默返回
 *     false——所以只能当后备，不能当首选。
 */
async function detectPlatform() {
  try {
    appInfo.value = await SystemService.AppInfo()
    const os = appInfo.value?.os ?? ''
    if (os) {
      markPlatform(os)
      return
    }
  } catch {
    // 落到下面的后备
  }
  markPlatform(System.IsWindows() ? 'windows' : System.IsMac() ? 'darwin' : '')
}

export async function bootstrap() {
  // 必须最先，且不能被后面任何一步的失败挡住——见 detectPlatform 的说明
  await detectPlatform()
  await refreshProjects()
  ffmpeg.value = await SystemService.FfmpegStatus()
  await refreshStoryDefaults()

  // 后端的一次性告警（如状态落盘失败）。Bus.Toast 一直存在但从无订阅者，
  // 这是它的第一个消费者。
  Events.On('app:toast', (ev: any) => {
    const msg = ev?.data?.message
    if (typeof msg === 'string' && msg) toast(msg, 'err')
  })

  Events.On('app:ffmpeg', (ev: any) => {
    ffmpeg.value = ev.data
  })

  // 全局故事状态：驱动侧栏状态点。没有这条通道，未打开的故事状态无从更新。
  Events.On('app:story-status', (ev: any) => {
    const d = ev?.data as { projectId?: string; storyId?: string; status?: StoryStatus }
    if (!d?.projectId || !d?.storyId) return
    const p = project(d.projectId)
    const s = p?.stories?.find((x) => x.storyId === d.storyId)
    if (s && d.status) s.status = d.status
    // 统计数字（已成片/运行中/待修复）由后端汇总，拿事件当触发器回填
    void refreshProject(d.projectId)
  })
}
