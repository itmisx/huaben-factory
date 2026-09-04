import { StoryStatus, StageState } from '../../bindings/huaben-factory/internal/model/models'

/** 故事状态 → 中文标签与配色档。标签取自设计稿，不用大白话。 */
export const STORY_STATUS: Record<string, { label: string; tone: Tone }> = {
  [StoryStatus.StatusDraft]: { label: '草稿', tone: 'idle' },
  [StoryStatus.StatusStoryboardReady]: { label: '分镜就绪', tone: 'idle' },
  [StoryStatus.StatusImagesDone]: { label: '画面就绪', tone: 'idle' },
  [StoryStatus.StatusAudioDone]: { label: '语音就绪', tone: 'idle' },
  [StoryStatus.StatusTimingReady]: { label: '时间轴就绪', tone: 'idle' },
  [StoryStatus.StatusCompositing]: { label: '合成中', tone: 'run' },
  [StoryStatus.StatusDone]: { label: '已完成', tone: 'ok' },
  [StoryStatus.StatusPartial]: { label: '部分完成', tone: 'warn' },
  [StoryStatus.StatusFailed]: { label: '失败', tone: 'err' },
}

export type Tone = 'idle' | 'ok' | 'run' | 'warn' | 'err'

export function storyStatus(s: string | undefined): { label: string; tone: Tone } {
  return STORY_STATUS[s ?? ''] ?? { label: '草稿', tone: 'idle' }
}

export const STAGE_LABEL: Record<string, string> = {
  storyboard: '剧本分镜',
  image: '分镜画面',
  audio: '语音合成',
  timing: '字幕时间轴',
  compose: '成片导出',
}

export const STAGE_ORDER = ['storyboard', 'image', 'audio', 'timing', 'compose']

export function stageTone(st: string | undefined): Tone {
  switch (st) {
    case StageState.StageDone:
    case StageState.StageSkipped:
      return 'ok'
    case StageState.StageRunning:
      return 'run'
    case StageState.StageFailed:
      return 'err'
    default:
      return 'idle'
  }
}

/** 秒 → mm:ss.mmm，与字幕时间轴一致。 */
export function clock(s: number | null | undefined): string {
  if (s == null) return '—'
  const m = Math.floor(s / 60)
  const rest = s - m * 60
  return `${String(m).padStart(2, '0')}:${rest.toFixed(3).padStart(6, '0')}`
}

export function seconds(s: number | null | undefined): string {
  return s == null ? '—' : `${s.toFixed(2)} 秒`
}
