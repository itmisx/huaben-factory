<script setup lang="ts">
import { ref } from 'vue'
import Modal from '../Modal.vue'
import { StoryService } from '../../../bindings/huaben-factory/internal/services'
import type { CreateStoryIn } from '../../../bindings/huaben-factory/internal/services/models'
import { attempt, refreshProject, goWorkbench } from '../../lib/store'
import { dialog, closeDialog } from '../../lib/dialogs'

const form = ref<CreateStoryIn>({
  title: '', topic: '', script: '',
  durationS: 60, aspectRatio: '16:9', style: 'whiteboard_color',
})
const busy = ref(false)

async function submit() {
  const pid = dialog.projectId
  if (!pid || !form.value.topic.trim() || busy.value) return
  busy.value = true
  const s = await attempt(() =>
    StoryService.Create(pid, {
      ...form.value,
      title: form.value.title.trim() || form.value.topic.trim(),
      topic: form.value.topic.trim(),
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
      <span>命题</span>
      <input v-model="form.topic" placeholder="如：光合作用是怎么回事" autofocus />
    </label>
    <p class="note mt-s">角色表与分镜由编剧依命题产出，无需在此填写。</p>

    <label class="field mt">
      <span>标题（留空则取命题）</span>
      <input v-model="form.title" />
    </label>

    <div class="triple mt">
      <label class="field">
        <span>目标时长（秒）</span>
        <input v-model.number="form.durationS" type="number" min="15" max="600" />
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
      <button class="primary" :disabled="!form.topic.trim() || busy" @click="submit">创建</button>
    </template>
  </Modal>
</template>

<style scoped>
.triple { display: grid; grid-template-columns: 1fr 1fr 1fr; gap: 12px; }
.mt { margin-top: 16px; }
.mt-s { margin-top: 8px; }
</style>
