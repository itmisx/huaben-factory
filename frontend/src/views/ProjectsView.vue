<script setup lang="ts">
import type { ProjectView } from '../../bindings/huaben-factory/internal/services/models'
import { projects, goStories } from '../lib/store'
import { openProjectCreate, openProjectEdit, openProjectDelete } from '../lib/dialogs'

// 新建/编辑/删除三个对话框由 App 统一挂载：侧栏、项目页、故事页都要能发起，
// 各自内嵌一份必然三处漂移。
function edit(p: ProjectView) { openProjectEdit(p) }
function remove(p: ProjectView) { openProjectDelete(p) }
</script>

<template>
  <div class="wrap">
    <header class="head">
      <div>
        <h1>项目</h1>
        <p class="sub">项目即剧集，其下的每一话是一个可独立成片的故事</p>
      </div>
      <button class="primary" @click="openProjectCreate">新建项目</button>
    </header>

    <div v-if="!projects.length" class="card empty">
      <h3>尚未创建项目</h3>
      <p class="sub">先建一个剧集，再在其下逐话创作。</p>
      <button class="primary" @click="openProjectCreate">新建项目</button>
    </div>

    <div v-else class="grid">
      <article v-for="p in projects" :key="p.projectId" class="card item">
        <div class="top" @click="goStories(p.projectId, true)">
          <div class="mark">剧</div>
          <div class="meta">
            <h3>{{ p.name }}</h3>
            <p class="sub desc">{{ p.description || '未填写简介' }}</p>
            <p class="note mono path">{{ p.workDir }}</p>
          </div>
        </div>

        <div class="stats">
          <div><span class="note">故事</span><b class="mono">{{ p.stats.stories }}</b></div>
          <div><span class="note">已成片</span><b class="mono">{{ p.stats.withVideo }}</b></div>
          <div><span class="note">运行中</span><b class="mono">{{ p.stats.running }}</b></div>
          <div><span class="note">待修复</span><b class="mono">{{ p.stats.needsFix }}</b></div>
        </div>

        <div class="ops">
          <span class="note mono">{{ p.updatedAt }}</span>
          <div class="spacer" />
          <button class="ghost sm" @click="edit(p)">编辑</button>
          <button class="danger sm" @click="remove(p)">删除</button>
        </div>
      </article>
    </div>



  </div>
</template>

<style scoped>
.wrap { padding: 28px 32px 40px; }
.head { display: flex; align-items: flex-start; justify-content: space-between; margin-bottom: 24px; }
.head .sub { margin: 6px 0 0; }

.empty { text-align: center; padding: 56px 20px; }
.empty .sub { margin: 8px 0 18px; }

.grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(400px, 1fr)); gap: 16px; }
.item { padding: 0; overflow: hidden; }
.top { display: flex; gap: 14px; padding: 20px 20px 16px; cursor: pointer; }
.mark {
  width: 44px; height: 44px; flex: none; border-radius: 10px;
  background: var(--accent-bg); border: 1px solid var(--accent-line); color: var(--accent);
  display: grid; place-items: center; font-size: 17px; font-weight: 600;
}
.meta { min-width: 0; }
.desc { margin: 5px 0 0; }
.path { margin: 6px 0 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }

.stats { display: flex; gap: 28px; padding: 0 20px 16px; }
.stats div { display: flex; flex-direction: column; gap: 3px; }
.stats b { font-size: 17px; font-weight: 600; }

.ops {
  display: flex; align-items: center; gap: 8px;
  padding: 12px 20px; border-top: 1px solid var(--line); background: var(--surface);
}
.spacer { flex: 1; }

.row { display: flex; gap: 8px; }
.row button { flex: none; }
.mt { margin-top: 16px; }
.mt-s { margin-top: 8px; }
.danger-fill { background: var(--err); }
.danger-fill:hover:not(:disabled) { background: var(--accent-hi); }
</style>
