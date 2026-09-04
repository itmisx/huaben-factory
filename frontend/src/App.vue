<script setup lang="ts">
import { onMounted, ref } from 'vue'
import SideBar from './components/SideBar.vue'
import ProjectsView from './views/ProjectsView.vue'
import StoriesView from './views/StoriesView.vue'
import SettingsView from './views/SettingsView.vue'
import WorkbenchView from './views/WorkbenchView.vue'
import { nav, toasts, bootstrap } from './lib/store'

const projectsView = ref<InstanceType<typeof ProjectsView> | null>(null)

// 侧栏的「+」要能在任意页面唤起新建项目：先切到项目页，再让它开对话框。
async function newProject() {
  nav.view = 'projects'
  await Promise.resolve()
  projectsView.value?.openCreate()
}

onMounted(bootstrap)
</script>

<template>
  <div class="app">
    <SideBar @new-project="newProject" />

    <main class="main">
      <ProjectsView v-if="nav.view === 'projects'" ref="projectsView" />
      <StoriesView v-else-if="nav.view === 'stories'" />
      <SettingsView v-else-if="nav.view === 'settings'" />
      <WorkbenchView v-else-if="nav.view === 'workbench'" />
    </main>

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
