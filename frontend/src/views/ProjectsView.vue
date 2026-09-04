<script setup lang="ts">
import { ref } from 'vue'
import Modal from '../components/Modal.vue'
import { ProjectService, SystemService } from '../../bindings/huaben-factory/internal/services'
import type { ProjectView } from '../../bindings/huaben-factory/internal/services/models'
import { projects, goStories, refreshProjects, attempt, toast } from '../lib/store'

const editing = ref<ProjectView | null>(null)
const removing = ref<ProjectView | null>(null)
const creating = ref(false)

const form = ref({ name: '', description: '', workDir: '' })
const defaultDir = ref('')
const confirmName = ref('')
const busy = ref(false)

defineExpose({ openCreate })

async function openCreate() {
  form.value = { name: '', description: '', workDir: '' }
  // 默认目录先展示出来，用户才知道"不填"意味着放哪
  defaultDir.value = (await attempt(() => ProjectService.DefaultWorkDir())) ?? ''
  creating.value = true
}

function openEdit(p: ProjectView) {
  editing.value = p
  form.value = { name: p.name, description: p.description, workDir: p.workDir }
}

async function pickDir() {
  const d = await attempt(() => SystemService.PickDirectory('选择项目工作目录'))
  if (d) form.value.workDir = d
}

async function submitCreate() {
  if (!form.value.name.trim() || busy.value) return
  busy.value = true
  const p = await attempt(() =>
    ProjectService.Create({
      name: form.value.name.trim(),
      description: form.value.description.trim(),
      workDir: form.value.workDir.trim(),
    }),
  )
  busy.value = false
  if (!p) return
  creating.value = false
  await refreshProjects()
  goStories(p.projectId)
}

async function submitEdit() {
  const p = editing.value
  if (!p || !form.value.name.trim() || busy.value) return
  busy.value = true
  const r = await attempt(() =>
    ProjectService.Update(p.projectId, {
      name: form.value.name.trim(),
      description: form.value.description.trim(),
    }),
  )
  busy.value = false
  if (!r) return
  editing.value = null
  await refreshProjects()
}

async function submitDelete() {
  const p = removing.value
  if (!p || busy.value) return
  busy.value = true
  // 后端要求名称完全匹配才放行——防的是误删整个剧集
  const r = await attempt(() => ProjectService.Delete(p.projectId, confirmName.value.trim()))
  busy.value = false
  if (r === null) return
  removing.value = null
  confirmName.value = ''
  toast(`已删除「${p.name}」`, 'ok')
  await refreshProjects()
}
</script>

<template>
  <div class="wrap">
    <header class="head">
      <div>
        <h1>项目</h1>
        <p class="sub">项目即剧集，其下的每一话是一个可独立成片的故事</p>
      </div>
      <button class="primary" @click="openCreate">新建项目</button>
    </header>

    <div v-if="!projects.length" class="card empty">
      <h3>尚未创建项目</h3>
      <p class="sub">先建一个剧集，再在其下逐话创作。</p>
      <button class="primary" @click="openCreate">新建项目</button>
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
          <button class="ghost sm" @click="openEdit(p)">编辑</button>
          <button class="danger sm" @click="removing = p; confirmName = ''">删除</button>
        </div>
      </article>
    </div>

    <Modal v-if="creating" title="新建项目" @close="creating = false">
      <label class="field">
        <span>名称</span>
        <input v-model="form.name" placeholder="如：科普系列" autofocus />
      </label>
      <label class="field mt">
        <span>简介</span>
        <input v-model="form.description" placeholder="面向中学生的科学常识短片" />
      </label>
      <label class="field mt">
        <span>工作目录</span>
        <div class="row">
          <input v-model="form.workDir" :placeholder="defaultDir" />
          <button class="ghost" @click="pickDir">自定义</button>
        </div>
      </label>
      <p class="note mt-s">留空即使用上方默认目录。目录一经绑定不可更改。</p>

      <template #actions>
        <button class="ghost" @click="creating = false">取消</button>
        <button class="primary" :disabled="!form.name.trim() || busy" @click="submitCreate">创建</button>
      </template>
    </Modal>

    <Modal v-if="editing" title="编辑项目" @close="editing = null">
      <label class="field">
        <span>名称</span>
        <input v-model="form.name" autofocus />
      </label>
      <label class="field mt">
        <span>简介</span>
        <input v-model="form.description" />
      </label>
      <label class="field mt">
        <span>工作目录</span>
        <input :value="form.workDir" class="mono" disabled />
      </label>
      <p class="note mt-s">工作目录一经绑定即锁定，避免既有产物与新路径失联。</p>

      <template #actions>
        <button class="ghost" @click="editing = null">取消</button>
        <button class="primary" :disabled="!form.name.trim() || busy" @click="submitEdit">保存</button>
      </template>
    </Modal>

    <Modal v-if="removing" title="删除项目" @close="removing = null">
      <p class="sub">
        将删除「{{ removing.name }}」及其下 <b class="mono">{{ removing.stats.stories }}</b> 个故事的全部产物，不可撤销。
      </p>
      <label class="field mt">
        <span>请输入项目名称以确认</span>
        <input v-model="confirmName" :placeholder="removing.name" autofocus />
      </label>

      <template #actions>
        <button class="ghost" @click="removing = null">取消</button>
        <button
          class="primary danger-fill"
          :disabled="confirmName.trim() !== removing.name || busy"
          @click="submitDelete"
        >删除</button>
      </template>
    </Modal>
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
