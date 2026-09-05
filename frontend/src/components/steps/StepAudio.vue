<script setup lang="ts">
import { computed } from 'vue'
import StatusDot from '../StatusDot.vue'
import { StoryService } from '../../../bindings/huaben-factory/internal/services'
import type { Tone } from '../../lib/format'
import { seconds } from '../../lib/format'
import { attempt, toast } from '../../lib/store'
import { story, lineState, lineAudio, artifactURL } from '../../lib/workbench'

const panels = computed(() => story.value?.storyboard?.panels ?? [])
const characters = computed(() => story.value?.storyboard?.characters ?? [])

const total = computed(() =>
  panels.value.reduce((n, p) => n + (p.lines?.length ?? 0), 0),
)
const done = computed(() =>
  panels.value.reduce(
    (n, p) => n + (p.lines ?? []).filter((l, i) => hasAudio(p.panel_id, i, l.audio_file)).length, 0),
)

function key(panelId: string, i: number) {
  return `${panelId}/${i}`
}

/**
 * 音频地址优先取事件带回来的：故事板要到整步收尾才落盘并回传，
 * 只读 line.audio_file 的话，合成完的句子得等整步跑完才试听得了。
 */
function audioSrc(panelId: string, i: number, rel?: string): string {
  const p = lineAudio[key(panelId, i)] || rel
  return p ? artifactURL(p) : ''
}

function hasAudio(panelId: string, i: number, rel?: string): boolean {
  return !!(lineAudio[key(panelId, i)] || rel)
}

function tone(panelId: string, i: number, hasAudio: boolean): Tone {
  const s = lineState[key(panelId, i)]
  if (s === 'running') return 'run'
  if (s === 'failed') return 'err'
  return hasAudio ? 'ok' : 'idle'
}

function speakerName(id: string): string {
  if (id === 'narrator') return '旁白'
  return characters.value.find((c) => c.id === id)?.name ?? id
}

async function resynth(panelId: string, i: number) {
  const s = story.value
  if (!s) return
  const r = await attempt(() => StoryService.ResynthLine(s.projectId, s.storyId, panelId, i))
  if (r !== null) toast('已提交重合成', 'ok')
}
</script>

<template>
  <div v-if="!total" class="card empty">
    <h3>尚无台词</h3>
    <p class="sub">请先完成剧本分镜。</p>
  </div>

  <div v-else class="col">
    <section class="card head">
      <div>
        <h3>语音合成</h3>
        <p class="sub mt-s">时长由 ffprobe 实测，字幕时间轴据此排布</p>
      </div>
      <div class="spacer" />
      <div class="tally">
        <span class="note">已合成</span>
        <b class="mono">{{ done }} / {{ total }}</b>
      </div>
    </section>

    <section v-for="p in panels" :key="p.panel_id" class="card">
      <div class="card-head">
        <span class="mono pid">{{ p.panel_id }}</span>
        <h3>{{ p.scene }}</h3>
      </div>

      <div class="lines">
        <div v-for="(l, i) in p.lines ?? []" :key="i" class="line">
          <StatusDot :tone="tone(p.panel_id, i, hasAudio(p.panel_id, i, l.audio_file))" />
          <span class="badge" :class="l.speaker === 'narrator' ? 'idle' : 'err'">
            {{ speakerName(l.speaker) }}
          </span>
          <p class="text">{{ l.text }}</p>
          <span class="note mono dur">{{ seconds(l.duration_s) }}</span>
          <audio
            v-if="hasAudio(p.panel_id, i, l.audio_file)"
            :src="audioSrc(p.panel_id, i, l.audio_file)" controls preload="none"
          />
          <button
            class="ghost sm" :disabled="story?.running"
            @click="resynth(p.panel_id, i)"
          >重合成</button>
        </div>
      </div>
    </section>
  </div>
</template>

<style scoped>
.empty { text-align: center; padding: 56px 20px; }
.col { display: flex; flex-direction: column; gap: 14px; }
.head { display: flex; align-items: center; }
.head .sub { margin: 0; }
.spacer { flex: 1; }
.tally { display: flex; flex-direction: column; align-items: flex-end; gap: 3px; }
.tally b { font-size: 18px; font-weight: 600; }

.card-head { display: flex; align-items: baseline; gap: 10px; margin-bottom: 12px; }
.pid { font-size: 11px; color: var(--fg-3); }

.lines { display: flex; flex-direction: column; gap: 8px; }
.line {
  display: flex; align-items: center; gap: 12px;
  background: var(--input); border: 1px solid var(--line);
  border-radius: var(--r-btn); padding: 9px 12px;
}
.line .badge { flex: none; }
.text { flex: 1; margin: 0; font-size: 13px; line-height: 1.6; min-width: 0; }
.dur { flex: none; width: 62px; text-align: right; }
audio { height: 30px; flex: none; width: 210px; }
.mt-s { margin-top: 5px; }
</style>
