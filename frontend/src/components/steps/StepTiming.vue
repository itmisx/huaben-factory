<script setup lang="ts">
import { computed } from 'vue'
import { clock, seconds } from '../../lib/format'
import { story, artifactURL } from '../../lib/workbench'

const panels = computed(() => story.value?.storyboard?.panels ?? [])

/** 展平成一条按时间排序的台词轨——字幕就是按这个顺序烧进画面的。 */
const track = computed(() => {
  const rows: {
    panelId: string; idx: number; speaker: string; text: string
    start: number | null | undefined; dur: number | null | undefined
  }[] = []
  for (const p of panels.value) {
    ;(p.lines ?? []).forEach((l, i) => {
      rows.push({
        panelId: p.panel_id, idx: i, speaker: l.speaker, text: l.text,
        start: l.start_s, dur: l.duration_s,
      })
    })
  }
  return rows.sort((a, b) => (a.start ?? 0) - (b.start ?? 0))
})

const totalS = computed(() => {
  const last = panels.value[panels.value.length - 1]
  if (!last) return 0
  return (last.show_start_s ?? 0) + (last.show_duration_s ?? 0)
})

const characters = computed(() => story.value?.storyboard?.characters ?? [])
function speakerName(id: string): string {
  if (id === 'narrator') return '旁白'
  return characters.value.find((c) => c.id === id)?.name ?? id
}
</script>

<template>
  <div v-if="!track.length || track[0].start == null" class="card empty">
    <h3>尚无时间轴</h3>
    <p class="sub">时间轴由画面与语音共同决定，需先完成前两步。</p>
  </div>

  <div v-else class="col">
    <section class="card head">
      <div>
        <h3>字幕时间轴</h3>
        <p class="sub mt-s">起点与时长由实测语音排布，片头留白 0.30 秒、格间缓冲 0.35 秒</p>
      </div>
      <div class="spacer" />
      <div class="tally">
        <span class="note">成片时长</span>
        <b class="mono">{{ seconds(totalS) }}</b>
      </div>
      <a class="ghost-link mono" :href="artifactURL('subtitle.srt')" target="_blank">subtitle.srt</a>
    </section>

    <section class="card">
      <h3>分镜排布</h3>
      <table class="tbl mt">
        <thead>
          <tr><th>分镜</th><th>场景</th><th>起点</th><th>时长</th></tr>
        </thead>
        <tbody>
          <tr v-for="p in panels" :key="p.panel_id">
            <td class="mono">{{ p.panel_id }}</td>
            <td>{{ p.scene }}</td>
            <td class="mono">{{ clock(p.show_start_s) }}</td>
            <td class="mono">{{ seconds(p.show_duration_s) }}</td>
          </tr>
        </tbody>
      </table>
    </section>

    <section class="card">
      <h3>字幕轨</h3>
      <table class="tbl mt">
        <thead>
          <tr><th>序</th><th>说话人</th><th>台词</th><th>起点</th><th>时长</th></tr>
        </thead>
        <tbody>
          <tr v-for="(r, i) in track" :key="`${r.panelId}/${r.idx}`">
            <td class="mono dim">{{ String(i + 1).padStart(2, '0') }}</td>
            <td>
              <span class="badge" :class="r.speaker === 'narrator' ? 'idle' : 'err'">
                {{ speakerName(r.speaker) }}
              </span>
            </td>
            <td class="text">{{ r.text }}</td>
            <td class="mono">{{ clock(r.start) }}</td>
            <td class="mono">{{ seconds(r.dur) }}</td>
          </tr>
        </tbody>
      </table>
    </section>
  </div>
</template>

<style scoped>
.empty { text-align: center; padding: 56px 20px; }
.col { display: flex; flex-direction: column; gap: 14px; }
.head { display: flex; align-items: center; gap: 16px; }
.head .sub { margin: 0; }
.spacer { flex: 1; }
.tally { display: flex; flex-direction: column; align-items: flex-end; gap: 3px; }
.tally b { font-size: 18px; font-weight: 600; }
.ghost-link {
  font-size: 12px; color: var(--fg-2); text-decoration: none;
  border: 1px solid var(--line-hi); border-radius: var(--r-btn); padding: 7px 12px;
}
.ghost-link:hover { color: var(--fg); }

.tbl { width: 100%; border-collapse: collapse; font-size: 13px; }
th {
  text-align: left; font-size: 12px; font-weight: 400; color: var(--fg-2);
  padding: 0 10px 8px; border-bottom: 1px solid var(--line);
}
td { padding: 9px 10px; border-bottom: 1px solid var(--line); vertical-align: middle; }
tbody tr:last-child td { border-bottom: none; }
.text { line-height: 1.6; }
.mt { margin-top: 12px; }
</style>
