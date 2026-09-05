<script setup lang="ts">
import { onMounted } from 'vue'
import SideBar from './components/SideBar.vue'
import WindowControls from './components/WindowControls.vue'
import ProjectFormDialog from './components/dialogs/ProjectFormDialog.vue'
import ProjectDeleteDialog from './components/dialogs/ProjectDeleteDialog.vue'
import StoryCreateDialog from './components/dialogs/StoryCreateDialog.vue'
import StoryRenameDialog from './components/dialogs/StoryRenameDialog.vue'
import StoryDeleteDialog from './components/dialogs/StoryDeleteDialog.vue'
import ProjectsView from './views/ProjectsView.vue'
import StoriesView from './views/StoriesView.vue'
import SettingsView from './views/SettingsView.vue'
import WorkbenchView from './views/WorkbenchView.vue'
import { nav, toasts, isWindows, bootstrap, dismissToast } from './lib/store'
import { dialog } from './lib/dialogs'

onMounted(bootstrap)
</script>

<template>
  <div class="app">
    <SideBar />

    <!-- Windows 无边框，三个窗口按钮由前端画在右上角；mac 由系统画在左上角，
         这里不渲染。isWindows 要等 AppInfo 回来才为真，此前按无边框处理会
         在别的平台上凭空多出三个按钮。 -->
    <WindowControls v-if="isWindows" />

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
      <div v-for="t in toasts" :key="t.id" class="toast" :class="t.kind">
        <span class="msg">{{ t.text }}</span>
        <template v-if="t.action">
          <button class="act" @click="t.action.run(); dismissToast(t.id)">{{ t.action.label }}</button>
          <button class="close" title="关闭" @click="dismissToast(t.id)">×</button>
        </template>
      </div>
    </div>
  </div>
</template>

<style scoped>
.app { display: flex; height: 100%; }
/* 顶部让出的空带由 --titlebar-inset 统一给出：mac 让给系统的红黄绿三个按钮，
   Windows 让给自绘的最小化/最大化/关闭。侧栏那半截在 SideBar.vue 里。
   padding 而非 margin：.main 自身滚动，内容要从空带下方开始。 */
.main { flex: 1; min-width: 0; overflow-y: auto; padding-top: var(--main-titlebar-inset); }
/* 工作台自己管滚动（步骤条与状态栏要吸住），故整页不滚 */
.main:has(> .wb) { overflow: hidden; }

.toasts {
  position: fixed; right: 20px; bottom: 20px; z-index: 80;
  display: flex; flex-direction: column; gap: 8px; align-items: flex-end;
}
.toast {
  max-width: 440px; padding: 11px 14px; border-radius: var(--r-btn);
  font-size: 13px; line-height: 1.6;
  background: var(--card); border: 1px solid var(--line-hi);
  display: flex; align-items: flex-start; gap: 10px;
}
.toast .msg { flex: 1; }
.toast .act {
  height: 24px; padding: 0 10px; flex: none; font-size: 12px;
  background: transparent; border: 1px solid currentColor; color: inherit;
  border-radius: var(--r-ctl);
}
.toast .act:hover { background: rgba(255, 255, 255, .08); }
.toast .close {
  height: 24px; width: 20px; padding: 0; flex: none; font-size: 15px; line-height: 1;
  background: transparent; border: none; color: inherit; opacity: .6;
}
.toast .close:hover { opacity: 1; background: transparent; }
.toast.err { background: var(--err-bg); border-color: var(--err-line); color: var(--err); }
.toast.ok { background: var(--ok-bg); border-color: var(--ok-line); color: var(--ok); }
</style>
