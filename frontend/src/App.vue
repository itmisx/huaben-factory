<script setup lang="ts">
import { onMounted } from 'vue'
import SideBar from './components/SideBar.vue'
import ProjectFormDialog from './components/dialogs/ProjectFormDialog.vue'
import ProjectDeleteDialog from './components/dialogs/ProjectDeleteDialog.vue'
import StoryCreateDialog from './components/dialogs/StoryCreateDialog.vue'
import StoryRenameDialog from './components/dialogs/StoryRenameDialog.vue'
import StoryDeleteDialog from './components/dialogs/StoryDeleteDialog.vue'
import ProjectsView from './views/ProjectsView.vue'
import StoriesView from './views/StoriesView.vue'
import SettingsView from './views/SettingsView.vue'
import WorkbenchView from './views/WorkbenchView.vue'
import { nav, toasts, bootstrap } from './lib/store'
import { dialog } from './lib/dialogs'

onMounted(bootstrap)
</script>

<template>
  <div class="app">
    <SideBar />

    <main class="main">
      <ProjectsView v-if="nav.view === 'projects'" />
      <StoriesView v-else-if="nav.view === 'stories'" />
      <SettingsView v-else-if="nav.view === 'settings'" />
      <WorkbenchView v-else-if="nav.view === 'workbench'" />
    </main>

    <!-- 对话框挂在这里而非各视图内：同一个「新建故事」侧栏与列表页都要能发起，
         挂在视图里会随视图切换而消失，也会在三处各复制一份表单 -->
    <ProjectFormDialog v-if="dialog.kind === 'project-create'" mode="create" />
    <ProjectFormDialog v-else-if="dialog.kind === 'project-edit'" mode="edit" />
    <ProjectDeleteDialog v-else-if="dialog.kind === 'project-delete'" />
    <StoryCreateDialog v-else-if="dialog.kind === 'story-create'" />
    <StoryRenameDialog v-else-if="dialog.kind === 'story-rename'" />
    <StoryDeleteDialog v-else-if="dialog.kind === 'story-delete'" />

    <div class="toasts">
      <div v-for="t in toasts" :key="t.id" class="toast" :class="t.kind">{{ t.text }}</div>
    </div>
  </div>
</template>

<style scoped>
.app { display: flex; height: 100%; }
.main { flex: 1; min-width: 0; overflow-y: auto; }
/* 工作台自己管滚动（步骤条与状态栏要吸住），故整页不滚 */
.main:has(> .wb) { overflow: hidden; }

.toasts {
  position: fixed; right: 20px; bottom: 20px; z-index: 80;
  display: flex; flex-direction: column; gap: 8px; align-items: flex-end;
}
.toast {
  max-width: 420px; padding: 11px 14px; border-radius: var(--r-btn);
  font-size: 13px; line-height: 1.6;
  background: var(--card); border: 1px solid var(--line-hi);
}
.toast.err { background: var(--err-bg); border-color: var(--err-line); color: var(--err); }
.toast.ok { background: var(--ok-bg); border-color: var(--ok-line); color: var(--ok); }
</style>
