<script setup lang="ts">
import { ref, watch } from 'vue'
import { StoryService } from '../../../bindings/huaben-factory/internal/services'
import type { UpdateStoryIn } from '../../../bindings/huaben-factory/internal/services/models'
import { STAGE_LABEL } from '../../lib/format'
import { attempt, toast, refreshProject, storyDefaults } from '../../lib/store'
import { story, reload } from '../../lib/workbench'

// 兜底值取设置页「基础」组，不在这里另写一份：DefaultStyle 的注释已经说过
// 「四处各写一份必然漂移」，而这里正是漏网的那一处——改了后端默认档，
// 表单仍会预填旧值。
const form = ref<UpdateStoryIn>({
  title: '', topic: '', script: '',
  durationS: storyDefaults.value.durationS,
  aspectRatio: storyDefaults.value.aspectRatio,
  style: storyDefaults.value.style,
})
const busy = ref(false)
const invalidated = ref<string[]>([])

watch(story, (s) => {
  if (!s) return
  form.value = {
    title: s.title, topic: s.topic, script: s.script,
    durationS: s.storyboard?.duration_target_s ?? storyDefaults.value.durationS,
    aspectRatio: s.storyboard?.aspect_ratio ?? storyDefaults.value.aspectRatio,
    style: s.storyboard?.style ?? storyDefaults.value.style,
  }
}, { immediate: true })

async function save() {
  const s = story.value
  if (!s || busy.value) return
  busy.value = true
  const r = await attempt(() => StoryService.Update(s.projectId, s.storyId, {
    ...form.value,
    durationS: Number(form.value.durationS) || 60,
  }))
  busy.value = false
  if (!r) return
  // 后端返回被本次改动作废的阶段——故事简述变了，已有分镜就不再对应
  invalidated.value = r[1] ?? []
  if (invalidated.value.length) {
    toast(`已保存；${invalidated.value.length} 个步骤因此需要重跑`, 'ok')
  } else {
    toast('已保存', 'ok')
  }
  await reload()
  await refreshProject(s.projectId)
}
</script>

<template>
  <div v-if="story" class="col">
    <section class="card">
      <h3>基本信息</h3>
      <p class="sub mt-s">故事简述与目标时长决定编剧的产出；改动会作废受影响的后续步骤。</p>

      <label class="field mt">
        <span>标题</span>
        <input v-model="form.title" :disabled="story.running" />
      </label>
      <label class="field mt">
        <span>故事简述</span>
        <input v-model="form.topic" :disabled="story.running" />
      </label>
      <p class="note mt-s">简述是喂给编剧的输入，改它会作废分镜；标题只是这一话的名字，随时可改。</p>

      <div class="triple mt">
        <label class="field">
          <span>目标时长（秒）</span>
          <input v-model.number="form.durationS" type="number" min="15" max="180" :disabled="story.running" />
        </label>
        <label class="field">
          <span>画幅</span>
          <select v-model="form.aspectRatio" :disabled="story.running">
            <option value="16:9">16:9 横屏</option>
            <option value="9:16">9:16 竖屏</option>
          </select>
        </label>
        <label class="field">
          <span>画风</span>
          <select v-model="form.style" :disabled="story.running">
            <option value="full_color">全彩插画</option>
            <option value="whiteboard_color">白板淡彩</option>
            <option value="whiteboard_bw">白板黑白</option>
          </select>
        </label>
      </div>

      <label class="field mt">
        <span>现成脚本（可选）</span>
        <textarea v-model="form.script" rows="5" :disabled="story.running" />
      </label>

      <!-- 后端返回的是阶段名（storyboard/image…），直接显示等于把内部标识摆给用户看 -->
      <div v-if="invalidated.length" class="warn-box mt">
        因本次改动需重跑：{{ invalidated.map((n) => STAGE_LABEL[n] ?? n).join('、') }}
      </div>

      <div class="ops mt">
        <button class="primary" :disabled="busy || story.running" @click="save">保存</button>
      </div>
    </section>
  </div>
</template>

<style scoped>
.col { max-width: 860px; }
.triple { display: grid; grid-template-columns: 1fr 1fr 1fr; gap: 12px; }
.mt { margin-top: 16px; } .mt-s { margin-top: 6px; }
.ops { display: flex; justify-content: flex-end; }
.warn-box {
  padding: 10px 12px; border-radius: var(--r-btn); font-size: 13px;
  background: var(--warn-bg); border: 1px solid var(--warn-line); color: var(--warn);
}
</style>
