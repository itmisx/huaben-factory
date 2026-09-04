<script setup lang="ts">
import { ref } from 'vue'
import Modal from '../Modal.vue'
import { ProjectService } from '../../../bindings/huaben-factory/internal/services'
import { attempt, toast, refreshProjects, goProjects, nav } from '../../lib/store'
import { dialog, closeDialog } from '../../lib/dialogs'

const confirmName = ref('')
const busy = ref(false)

async function submit() {
  const p = dialog.project
  if (!p || busy.value) return
  busy.value = true
  // 后端要求名称完全匹配才放行——防的是误删整个剧集
  const r = await attempt(() => ProjectService.Delete(p.projectId, confirmName.value.trim()))
  busy.value = false
  if (r === null) return
  const wasOpen = nav.projectId === p.projectId
  closeDialog()
  toast(`已删除「${p.name}」`, 'ok')
  await refreshProjects()
  // 删掉的正是当前正在看的项目，留在原页面会是一片空白
  if (wasOpen) goProjects()
}
</script>

<template>
  <Modal v-if="dialog.project" title="删除项目" @close="closeDialog">
    <p class="sub">
      将删除「{{ dialog.project.name }}」及其下
      <b class="mono">{{ dialog.project.stats.stories }}</b>
      个故事的全部产物，不可撤销。
    </p>
    <label class="field mt">
      <span>请输入项目名称以确认</span>
      <input v-model="confirmName" :placeholder="dialog.project.name" autofocus @keyup.enter="submit" />
    </label>

    <template #actions>
      <button class="ghost" @click="closeDialog">取消</button>
      <button
        class="primary danger-fill"
        :disabled="confirmName.trim() !== dialog.project.name || busy"
        @click="submit"
      >删除</button>
    </template>
  </Modal>
</template>

<style scoped>
.mt { margin-top: 16px; }
.danger-fill { background: var(--err); }
.danger-fill:hover:not(:disabled) { background: var(--accent-hi); }
</style>
