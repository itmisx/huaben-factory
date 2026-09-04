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
export const lineState = reactive<Record<string, string>>({})
export const lastError = ref('')

let off: (() => void) | null = null
let bound = ''

export async function openStory(projectId: string, storyId: string) {
  detach()
  story.value = null
  composeProgress.value = 0
  lastError.value = ''
  for (const k of Object.keys(panelState)) delete panelState[k]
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
        // 阶段收尾时补拉一次：产物路径与派生字段只有后端算得准
        if (d.state === StageState.StageDone || d.state === StageState.StageFailed) void reload()
        break
      case 'panel':
        panelState[d.panelId] = d.state
        if (d.error) lastError.value = d.error
        break
      case 'line':
        lineState[d.lineKey] = d.state
        if (d.error) lastError.value = d.error
        break
      case 'compose':
        composeProgress.value = d.progress ?? 0
        if (d.state === 'done') void reload()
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

/** 素材 URL。Route "/artifacts" 由 ArtifactService 提供，支持 Range，视频可拖进度。 */
export function artifactURL(rel: string | undefined | null): string {
  const s = story.value
  if (!s || !rel) return ''
  return `/artifacts/${s.projectId}/${s.storyId}/${rel}`
}
