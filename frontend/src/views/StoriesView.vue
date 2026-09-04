<script setup lang="ts">
import { computed, ref } from 'vue'
import Modal from '../components/Modal.vue'
import StatusBadge from '../components/StatusBadge.vue'
import { StoryService, SystemService } from '../../bindings/huaben-factory/internal/services'
import type { CreateStoryIn } from '../../bindings/huaben-factory/internal/services/models'
import type { StorySummary } from '../../bindings/huaben-factory/internal/model/models'
import { storyStatus } from '../lib/format'
import {
  nav, currentProject, goProjects, goWorkbench,
  refreshProject, attempt, toast,
} from '../lib/store'

const p = computed(() => currentProject())
const stories = computed(() => p.value?.stories ?? [])

const creating = ref(false)
const removing = ref<StorySummary | null>(null)
const busy = ref(false)

const blank: CreateStoryIn = {
  title: '', topic: '', script: '',
  durationS: 60, aspectRatio: '16:9', style: 'whiteboard_bw',
}
const form = ref<CreateStoryIn>({ ...blank })

function openCreate() {
  form.value = { ...blank }
  creating.value = true
}

async function submitCreate() {
  if (!p.value || !form.value.topic.trim() || busy.value) return
  busy.value = true
  const s = await attempt(() =>
    StoryService.Create(p.value!.projectId, {
      ...form.value,
      title: form.value.title.trim() || form.value.topic.trim(),
      topic: form.value.topic.trim(),
      durationS: Number(form.value.durationS) || 60,
    }),
  )
  busy.value = false
  if (!s) return
  creating.value = false
  await refreshProject(p.value.projectId)
  goWorkbench(p.value.projectId, s.storyId)
}

async function clone(s: StorySummary) {
  if (!p.value) return
  const r = await attempt(() => StoryService.Clone(p.value!.projectId, s.storyId))
  if (!r) return
  await refreshProject(p.value.projectId)
  toast(`已克隆为「${r.title}」`, 'ok')
}

async function submitDelete() {
  if (!p.value || !removing.value || busy.value) return
  busy.value = true
  const r = await attempt(() => StoryService.Delete(p.value!.projectId, removing.value!.storyId))
  busy.value = false
  if (r === null) return
  const name = removing.value.title
  removing.value = null
  await refreshProject(p.value.projectId)
  toast(`已删除「${name}」`, 'ok')
}

async function reveal() {
  if (p.value) await attempt(() => SystemService.RevealInFolder(p.value!.workDir))
}
</script>

<template>
  <div v-if="p" class="wrap">
    <header class="head">
      <nav class="crumbs">
        <a @click="goProjects">项目</a>
        <span class="sep">/</span>
        <b>{{ p.name }}</b>
      </nav>
      <button class="primary" @click="openCreate">新建故事</button>
    </header>

    <section class="card info">
      <div class="mark">剧</div>
      <div class="meta">
        <h2>{{ p.name }}</h2>
        <p class="sub">{{ p.description || '未填写简介' }}</p>
        <p class="note mono">{{ p.workDir }}</p>
      </div>
      <div class="stats">
        <div><span class="note">故事</span><b class="mono">{{ p.stats.stories }}</b></div>
        <div><span class="note">已成片</span><b class="mono">{{ p.stats.withVideo }}</b></div>
        <div><span class="note">运行中</span><b class="mono">{{ p.stats.running }}</b></div>
        <div><span class="note">待修复</span><b class="mono">{{ p.stats.needsFix }}</b></div>
      </div>
      <button class="ghost sm reveal" @click="reveal">在访达中显示</button>
    </section>

    <div v-if="!stories.length" class="card empty">
      <h3>该项目下尚无故事</h3>
      <p class="sub">给一个命题，编剧会产出分镜与角色。</p>
      <button class="primary" @click="openCreate">新建故事</button>
    </div>

    <table v-else class="list">
      <thead>
        <tr>
          <th>故事标题</th><th>状态</th><th>目标时长</th>
          <th>分镜</th><th>台词</th><th>更新时间</th><th></th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="s in stories" :key="s.storyId" @click="goWorkbench(p.projectId, s.storyId)">
          <td>
            <div class="note mono">第 {{ s.episode }} 话</div>
            <div class="title">{{ s.title }}</div>
          </td>
          <td><StatusBadge v-bind="storyStatus(s.status)" /></td>
          <td class="mono">—</td>
          <td class="mono">{{ s.panelCount || '—' }}<span v-if="s.panelCount" class="note"> 格</span></td>
          <td class="mono">{{ s.lineCount || '—' }}<span v-if="s.lineCount" class="note"> 句</span></td>
          <td class="mono note">{{ s.updatedAt }}</td>
          <td class="row-ops" @click.stop>
            <button class="ghost sm" @click="clone(s)">克隆</button>
            <button class="danger sm" @click="removing = s">删除</button>
          </td>
        </tr>
      </tbody>
    </table>

    <Modal v-if="creating" title="新建故事" wide @close="creating = false">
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
            <option value="whiteboard_bw">白板黑白</option>
            <option value="whiteboard_color">白板淡彩</option>
          </select>
        </label>
      </div>

      <label class="field mt">
        <span>现成脚本（可选，填写后编剧将据此改写而非重新构思）</span>
        <textarea v-model="form.script" rows="4" />
      </label>

      <template #actions>
        <button class="ghost" @click="creating = false">取消</button>
        <button class="primary" :disabled="!form.topic.trim() || busy" @click="submitCreate">创建</button>
      </template>
    </Modal>

    <Modal v-if="removing" title="删除故事" @close="removing = null">
      <p class="sub">将删除「{{ removing.title }}」及其全部产物（分镜、语音、成片），不可撤销。</p>
      <template #actions>
        <button class="ghost" @click="removing = null">取消</button>
        <button class="primary danger-fill" :disabled="busy" @click="submitDelete">删除</button>
      </template>
    </Modal>
  </div>
</template>

<style scoped>
.wrap { padding: 22px 32px 40px; }
.head { display: flex; align-items: center; justify-content: space-between; margin-bottom: 20px; }
.crumbs { display: flex; align-items: center; gap: 9px; font-size: 14px; }
.crumbs a { color: var(--fg-2); cursor: pointer; }
.crumbs a:hover { color: var(--fg); }
.sep { color: var(--fg-3); }

.info { display: flex; align-items: center; gap: 16px; margin-bottom: 22px; }
.mark {
  width: 52px; height: 52px; flex: none; border-radius: 12px;
  background: var(--accent-bg); border: 1px solid var(--accent-line); color: var(--accent);
  display: grid; place-items: center; font-size: 19px; font-weight: 600;
}
.meta { min-width: 0; flex: 1; }
.meta .sub { margin: 5px 0 0; }
.meta .mono { margin: 5px 0 0; }
.stats { display: flex; gap: 30px; }
.stats div { display: flex; flex-direction: column; gap: 3px; text-align: right; }
.stats b { font-size: 18px; font-weight: 600; }
.reveal { flex: none; }

.empty { text-align: center; padding: 52px 20px; }
.empty .sub { margin: 8px 0 18px; }

.list { width: 100%; border-collapse: separate; border-spacing: 0 8px; }
th {
  text-align: left; font-size: 12px; font-weight: 400; color: var(--fg-2);
  padding: 0 14px 4px;
}
tbody tr { background: var(--card); cursor: pointer; }
tbody tr:hover { background: var(--card-hi); }
td { padding: 12px 14px; border-top: 1px solid var(--line); border-bottom: 1px solid var(--line); }
td:first-child { border-left: 1px solid var(--line); border-radius: var(--r-card) 0 0 var(--r-card); }
td:last-child { border-right: 1px solid var(--line); border-radius: 0 var(--r-card) var(--r-card) 0; }
.title { font-size: 14px; margin-top: 2px; }
.row-ops { display: flex; gap: 6px; justify-content: flex-end; }

.triple { display: grid; grid-template-columns: 1fr 1fr 1fr; gap: 12px; }
.mt { margin-top: 16px; }
.mt-s { margin-top: 8px; }
.danger-fill { background: var(--err); }
.danger-fill:hover:not(:disabled) { background: var(--accent-hi); }
</style>
