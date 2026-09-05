// 工作台状态：一份 StoryView 快照 + 事件增量。
// 进入时全量拉一次，其后靠 story:<id> 主题的细粒度事件打补丁——
// 每次事件都重拉全量会让十几格的分镜页不停闪烁。
import { reactive, ref } from 'vue'
import { Events } from '@wailsio/runtime'
import { StoryService } from '../../bindings/huaben-factory/internal/services'
import type { StoryView } from '../../bindings/huaben-factory/internal/services/models'
import { StageState } from '../../bindings/huaben-factory/internal/model/models'
import { attempt, toast } from './store'

export const story = ref<StoryView | null>(null)
export const composeProgress = ref(0)
/** 各格/各句的瞬时运行态，仅存活于本次会话，不进 story.json。 */
export const panelState = reactive<Record<string, string>>({})

/**
 * 出图过程中，故事板要到整个阶段收尾才落盘并回传，因此画完的格子得靠事件
 * 带回来的路径先显示，否则要等全部画完才一起出现。
 */
export const panelImage = reactive<Record<string, string>>({})

/**
 * 每格的产出版本号，仅用于打破 WebView 的图片缓存。
 * 重绘后文件名不变、内容已变，URL 不换的话看到的仍是旧图；
 * 而版本号必须在**收到完成事件时**递增——先前是在提交重绘时就加，
 * 那一刻新图还没生成，等于把旧图重新缓存了一遍。
 */
export const panelRev = reactive<Record<string, number>>({})

/**
 * 成片与封面的版本号，同样只为打破缓存。
 *
 * 重新合成后 output/project.mp4 与 output/poster.jpg 都是原地覆盖，文件名不变。
 * 而 <video> 的 src / poster 是按约定拼出来的常量串——URL 一字未变，Vue 认为
 * 属性没有变化、根本不去碰 DOM，于是重跑成片这一步之后画面纹丝不动，
 * 看上去像「没重新生成」。实际上磁盘上早就是新的了。
 *
 * 与 panelRev 同一条规则：在**收到完成事件时**才递增。合成器返回时封面已经
 * 抽好，事件在那之后才发，所以这一刻加号是安全的；提交时就加则会把旧文件
 * 按新 URL 重新缓存一遍。
 */
export const composeRev = ref(0)
export const lineState = reactive<Record<string, string>>({})

/** 与出图同理：合成完的句子靠事件带回的路径先能试听，不必等整步跑完。 */
export const lineAudio = reactive<Record<string, string>>({})

/** 某格正在第几次重试。限流退避可能等十几秒，界面得能分清等待与卡死。 */
export const panelAttempt = reactive<Record<string, number>>({})
export const lastError = ref('')

let off: (() => void) | null = null
let bound = ''

export async function openStory(projectId: string, storyId: string) {
  detach()
  story.value = null
  composeProgress.value = 0
  composeRev.value = 0
  revBase.value = Date.now()
  lastError.value = ''
  for (const k of Object.keys(panelState)) delete panelState[k]
  for (const k of Object.keys(panelImage)) delete panelImage[k]
  for (const k of Object.keys(panelRev)) delete panelRev[k]
  for (const k of Object.keys(panelAttempt)) delete panelAttempt[k]
  for (const k of Object.keys(lineAudio)) delete lineAudio[k]
  for (const k of Object.keys(lineState)) delete lineState[k]

  const s = await attempt(() => StoryService.Get(projectId, storyId))
  if (!s) return
  story.value = s
  attach(storyId)
}

export async function reload() {
  const s = story.value
  if (!s) return
  const fresh = await attempt(() => StoryService.Get(s.projectId, s.storyId))
  if (fresh) story.value = fresh
}

function attach(storyId: string) {
  bound = storyId
  off = Events.On(`story:${storyId}`, (ev: any) => {
    const d = ev?.data
    if (!d?.type) return
    switch (d.type) {
      case 'stage':
        if (story.value?.stages) story.value.stages[d.stage] = d.state
        // 新的一轮开始，就抹掉上一轮的报错。
        //
        // 收口放在这里而不是各个发起处：运行到成片、单步重跑、单格重绘、
        // 单句重录都要先把某个阶段置为 running 才动手，挂在四个调用点上迟早漏掉一个。
        //
        // 先前只有 openStory 会清，于是报错一旦出现就一直挂在状态栏：改完重跑、
        // 这一轮明明成功了，那行红字还在，看不出到底修好没有。
        if (d.state === StageState.StageRunning) lastError.value = ''
        // 阶段收尾时补拉一次：产物路径与派生字段只有后端算得准
        if (d.state === StageState.StageDone || d.state === StageState.StageFailed) void reload()
        break
      case 'panel':
        panelState[d.panelId] = d.state
        if (d.state === 'done') {
          if (d.imageUrl) panelImage[d.panelId] = d.imageUrl
          panelRev[d.panelId] = (panelRev[d.panelId] ?? 0) + 1
          delete panelAttempt[d.panelId]
        }
        if (d.attempt) panelAttempt[d.panelId] = d.attempt
        if (d.error) lastError.value = d.error
        break
      case 'line':
        lineState[d.lineKey] = d.state
        if (d.state === 'done' && d.audioUrl) lineAudio[d.lineKey] = d.audioUrl
        if (d.error) lastError.value = d.error
        break
      case 'compose':
        composeProgress.value = d.progress ?? 0
        if (d.state === 'done') {
          composeRev.value++
          void reload()
        }
        break
      case 'story':
        if (story.value) story.value.status = d.state
        break
      case 'error':
        lastError.value = d.message ?? ''
        toast(d.message ?? '运行失败')
        break
    }
  })
}

export function detach() {
  if (off) off()
  off = null
  bound = ''
}

export function boundStory() {
  return bound
}

/**
 * 素材 URL 的版本基数，每次打开故事重取一次。
 *
 * 版本号原先从 0 起，而 openStory 又会把它清零——于是「?v=0」在不同时刻指向
 * 不同的文件内容：跑完一轮新画风、关掉应用再打开，URL 回到 ?v=0，WebView 就把
 * 这一轮之前缓存的旧图端出来，看上去像「重新生成没生效」。
 * 会被重置的版本号不是缓存击破，它反而保证了撞车。
 *
 * 基数取打开时刻，于是每次打开都是一批全新的 URL，必然重新取。代价是重读一遍
 * 本地文件——素材走 localhost 上的 ArtifactService，几十张图可以忽略。
 */
const revBase = ref(0)

/**
 * 素材 URL。Route "/artifacts" 由 ArtifactService 提供，支持 Range，视频可拖进度。
 *
 * 版本号写在这里而不是各调用点：五处取素材的地方，先前只有两处记得加，
 * 语音重录与角色定妆图重绘一样会看到旧文件。放进来就漏不掉了。
 * rev 供运行途中逐格递增（见 panelRev / composeRev），基数已保证跨次打开不撞车。
 */
export function artifactURL(rel: string | undefined | null, rev = 0): string {
  const s = story.value
  if (!s || !rel) return ''
  return `/artifacts/${s.projectId}/${s.storyId}/${rel}?v=${revBase.value}.${rev}`
}
