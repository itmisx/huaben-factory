<script setup lang="ts">
import { computed } from 'vue'
import VideoPlayer from '../VideoPlayer.vue'
import { StoryService } from '../../../bindings/huaben-factory/internal/services'
import { StageState } from '../../../bindings/huaben-factory/internal/model/models'
import { seconds } from '../../lib/format'
import { attempt, ffmpeg } from '../../lib/store'
import { story, composeProgress, composeRev, artifactURL } from '../../lib/workbench'

const composed = computed(() => story.value?.stages?.compose === StageState.StageDone)
const running = computed(() => story.value?.running ?? false)
const panels = computed(() => story.value?.storyboard?.panels ?? [])

const totalS = computed(() => {
  const last = panels.value[panels.value.length - 1]
  return last ? (last.show_start_s ?? 0) + (last.show_duration_s ?? 0) : 0
})
const lineCount = computed(() =>
  panels.value.reduce((n, p) => n + (p.lines?.length ?? 0), 0),
)

async function reveal() {
  const s = story.value
  if (!s) return
  // 路径由 Go 侧按故事目录拼接：前端只持有相对路径，先前直接把它当绝对路径
  // 传给 open(1)，被按应用的工作目录解析，点了毫无反应
  await attempt(() => StoryService.RevealArtifact(s.projectId, s.storyId, 'output/project.mp4'))
}

async function recompose() {
  const s = story.value
  if (!s || running.value) return
  await attempt(() => StoryService.Run(s.projectId, s.storyId, {
    stages: ['compose'], panels: [], lines: [], force: true,
  }))
}
</script>

<template>
  <div v-if="!ffmpeg?.found" class="card empty">
    <h3>FFmpeg 不可用</h3>
    <p class="sub">成片合成依赖 FFmpeg，其余步骤不受影响。可在应用设置的「合成」组指定其路径。</p>
  </div>

  <div v-else class="col">
    <section class="card head">
      <div>
        <h3>成片导出</h3>
        <p class="sub mt-s">画面、语音与字幕单次合成，不产生中间文件</p>
      </div>
      <div class="spacer" />
      <div class="tally"><span class="note">分镜</span><b class="mono">{{ panels.length }}</b></div>
      <div class="tally"><span class="note">台词</span><b class="mono">{{ lineCount }}</b></div>
      <div class="tally"><span class="note">时长</span><b class="mono">{{ seconds(totalS) }}</b></div>
    </section>

    <section class="card player">
      <!-- 带上版本号：重新合成是原地覆盖，URL 不换的话看到的仍是上一次的成片与封面 -->
      <VideoPlayer
        v-if="composed"
        :src="`${artifactURL('output/project.mp4')}?v=${composeRev}`"
        :poster="`${artifactURL('output/poster.jpg')}?v=${composeRev}`"
      />
      <div v-else class="pending">
        <template v-if="running">
          <div class="bar"><i :style="{ width: `${composeProgress * 100}%` }" /></div>
          <p class="sub mono">{{ Math.round(composeProgress * 100) }}%</p>
        </template>
        <template v-else>
          <h3>尚未合成</h3>
          <p class="sub">点击右上「运行到成片」，或在此重新合成。</p>
        </template>
      </div>

      <div class="ops">
        <span v-if="composed" class="note mono">output/project.mp4</span>
        <div class="spacer" />
        <button v-if="composed" class="ghost" @click="reveal">在文件夹中显示</button>
        <button class="primary" :disabled="running" @click="recompose">
          {{ composed ? '重新合成' : '开始合成' }}
        </button>
      </div>
    </section>
  </div>
</template>

<style scoped>
.empty { text-align: center; padding: 56px 20px; }
.empty .sub { margin-top: 8px; max-width: 460px; margin-inline: auto; line-height: 1.7; }
.col { display: flex; flex-direction: column; gap: 14px; }
.head { display: flex; align-items: center; gap: 30px; }
.head .sub { margin: 0; }
.spacer { flex: 1; }
.tally { display: flex; flex-direction: column; align-items: flex-end; gap: 3px; }
.tally b { font-size: 18px; font-weight: 600; }

.player { padding: 0; overflow: hidden; }
.pending {
  min-height: 280px; display: flex; flex-direction: column;
  align-items: center; justify-content: center; gap: 12px; background: var(--input);
}
.pending .sub { margin: 0; }
.bar {
  width: 320px; height: 5px; border-radius: 3px;
  background: var(--line); overflow: hidden;
}
.bar i { display: block; height: 100%; background: var(--run); transition: width .3s; }

.ops {
  display: flex; align-items: center; gap: 10px;
  padding: 13px 18px; border-top: 1px solid var(--line); background: var(--surface);
}
.mt-s { margin-top: 5px; }
</style>
