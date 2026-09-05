<script setup lang="ts">
import { computed, ref } from 'vue'
import Modal from '../Modal.vue'
import { StoryService } from '../../../bindings/huaben-factory/internal/services'
import type { CreateStoryIn } from '../../../bindings/huaben-factory/internal/services/models'
import { attempt, refreshProject, goWorkbench, storyDefaults } from '../../lib/store'
import { dialog, closeDialog } from '../../lib/dialogs'

// 画幅、画风、时长取设置页「基础」组的默认值，不再写死
const form = ref<CreateStoryIn>({
  title: '', topic: '', script: '',
  durationS: storyDefaults.value.durationS,
  aspectRatio: storyDefaults.value.aspectRatio,
  style: storyDefaults.value.style,
})
const busy = ref(false)

/**
 * 能否创建：后端要的是「简述或脚本至少有一个」，此处必须与之一致。
 * 原先只看简述，于是贴了脚本却没填简述时，「创建」是灰的而后端本来收得下——
 * 按钮点不动又不给理由，是最难自查的一种卡住。
 */
const canCreate = computed(() =>
  !!(form.value.topic.trim() || form.value.script.trim()),
)

/** 标题留空时的兜底。后端不收空标题，所以这里必须兜出一个非空值。 */
function fallbackTitle(): string {
  const topic = form.value.topic.trim()
  if (topic) return topic
  const line = form.value.script.trim().split('\n')[0]?.trim() ?? ''
  return line.length > 30 ? line.slice(0, 30) : line
}

async function submit() {
  const pid = dialog.projectId
  if (!pid || !canCreate.value || busy.value) return
  busy.value = true
  const s = await attempt(() =>
    StoryService.Create(pid, {
      ...form.value,
      title: form.value.title.trim() || fallbackTitle(),
      topic: form.value.topic.trim(),
      script: form.value.script.trim(),
      durationS: Number(form.value.durationS) || 60,
    }),
  )
  busy.value = false
  if (!s) return
  closeDialog()
  await refreshProject(pid)
  goWorkbench(pid, s.storyId)
}
</script>

<template>
  <Modal title="新建故事" wide @close="closeDialog">
    <label class="field">
      <span>标题（留空则取简述首句）</span>
      <input v-model="form.title" placeholder="如：光合作用" autofocus />
    </label>

    <label class="field mt">
      <span>故事简述</span>
      <input v-model="form.topic" placeholder="如：光合作用是怎么回事" />
    </label>
    <p class="note mt-s">角色表与分镜由编剧依故事简述产出，无需在此填写。</p>

    <div class="triple mt">
      <label class="field">
        <span>目标时长（秒）</span>
        <input v-model.number="form.durationS" type="number" min="15" max="180" />
      </label>
      <label class="field">
        <span>画幅</span>
        <select v-model="form.aspectRatio">
          <option value="16:9">16:9 横屏</option>
          <option value="9:16">9:16 竖屏</option>
        </select>
      </label>
      <label class="field">
        <span>画风</span>
        <select v-model="form.style">
          <option value="full_color">全彩插画</option>
          <option value="whiteboard_color">白板淡彩</option>
          <option value="whiteboard_bw">白板黑白</option>
        </select>
      </label>
    </div>

    <label class="field mt">
      <span>现成脚本（可选，填写后编剧将据此改写而非重新构思）</span>
      <textarea v-model="form.script" rows="4" />
    </label>

    <template #actions>
      <button class="ghost" @click="closeDialog">取消</button>
      <button class="primary" :disabled="!canCreate || busy" @click="submit">创建</button>
    </template>
  </Modal>
</template>

<style scoped>
.triple { display: grid; grid-template-columns: 1fr 1fr 1fr; gap: 12px; }
.mt { margin-top: 16px; }
.mt-s { margin-top: 8px; }
</style>
