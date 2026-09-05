<script setup lang="ts">
import { ref } from 'vue'
import Modal from '../Modal.vue'
import { StoryService } from '../../../bindings/huaben-factory/internal/services'
import { attempt, refreshProject, toast } from '../../lib/store'
import { dialog, closeDialog } from '../../lib/dialogs'

const title = ref(dialog.story?.title ?? '')
const busy = ref(false)

async function submit() {
  const st = dialog.story
  const pid = dialog.projectId
  const name = title.value.trim()
  if (!st || !pid || !name || busy.value) return
  busy.value = true

  // Update 收的是整份基本信息，只改标题得先取回当前值原样回填——
  // 漏填任一字段会被当成改动，进而作废后续阶段（见 StoryService.Update）。
  const cur = await attempt(() => StoryService.Get(pid, st.storyId))
  if (!cur) {
    busy.value = false
    return
  }
  const r = await attempt(() => StoryService.Update(pid, st.storyId, {
    title: name,
    topic: cur.topic,
    script: cur.script,
    durationS: cur.storyboard?.duration_target_s ?? 0,
    aspectRatio: cur.storyboard?.aspect_ratio ?? '',
    style: cur.storyboard?.style ?? '',
  }))
  busy.value = false
  if (!r) return
  closeDialog()
  await refreshProject(pid)
  toast('已重命名', 'ok')
}
</script>

<template>
  <Modal v-if="dialog.story" title="重命名故事" @close="closeDialog">
    <label class="field">
      <span>标题</span>
      <input v-model="title" autofocus @keyup.enter="submit" />
    </label>
    <p class="note mt-s">仅改动标题，不影响故事简述与既有分镜。</p>

    <template #actions>
      <button class="ghost" @click="closeDialog">取消</button>
      <button class="primary" :disabled="!title.trim() || busy" @click="submit">保存</button>
    </template>
  </Modal>
</template>

<style scoped>
.mt-s { margin-top: 8px; }
</style>
