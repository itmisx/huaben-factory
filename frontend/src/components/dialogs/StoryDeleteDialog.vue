<script setup lang="ts">
import { ref } from 'vue'
import Modal from '../Modal.vue'
import { StoryService } from '../../../bindings/huaben-factory/internal/services'
import { attempt, refreshProject, toast, nav, goStories } from '../../lib/store'
import { dialog, closeDialog } from '../../lib/dialogs'

const busy = ref(false)

async function submit() {
  const st = dialog.story
  const pid = dialog.projectId
  if (!st || !pid || busy.value) return
  busy.value = true
  const r = await attempt(() => StoryService.Delete(pid, st.storyId))
  busy.value = false
  if (r === null) return
  const wasOpen = nav.storyId === st.storyId
  const name = st.title
  closeDialog()
  await refreshProject(pid)
  toast(`已删除「${name}」`, 'ok')
  // 删掉的正是工作台里打开的那一话，留在原页面会指向不存在的故事
  if (wasOpen) goStories(pid)
}
</script>

<template>
  <Modal v-if="dialog.story" title="删除故事" @close="closeDialog">
    <p class="sub">将删除「{{ dialog.story.title }}」及其全部产物（分镜、语音、成片），不可撤销。</p>
    <template #actions>
      <button class="ghost" @click="closeDialog">取消</button>
      <button class="primary danger-fill" :disabled="busy" @click="submit">删除</button>
    </template>
  </Modal>
</template>

<style scoped>
.danger-fill { background: var(--err); }
.danger-fill:hover:not(:disabled) { background: var(--accent-hi); }
</style>
