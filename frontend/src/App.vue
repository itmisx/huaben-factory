<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { Events } from '@wailsio/runtime'
import { ProjectService, SystemService } from '../bindings/huaben-factory/internal/services'
import type { ProjectView } from '../bindings/huaben-factory/internal/services/models'
import type { Info as FfmpegInfo } from '../bindings/huaben-factory/internal/ffbin/models'

// M1 骨架：验证 Go ↔ Vue 的三条通道都通
//   ① Service 方法调用（自动生成的绑定）
//   ② 事件（app:ffmpeg）
//   ③ 磁盘持久化（新建的项目重启后仍在）
const projects = ref<ProjectView[]>([])
const ffmpeg = ref<FfmpegInfo | null>(null)
const newName = ref('')
const busy = ref(false)
const err = ref('')

async function refresh() {
  try {
    projects.value = (await ProjectService.List()) ?? []
  } catch (e) {
    err.value = String(e)
  }
}

async function create() {
  const name = newName.value.trim()
  if (!name || busy.value) return
  busy.value = true
  err.value = ''
  try {
    await ProjectService.Create({ name, description: '', workDir: '' })
    newName.value = ''
    await refresh()
  } catch (e) {
    err.value = String(e)
  } finally {
    busy.value = false
  }
}

async function remove(p: ProjectView) {
  try {
    // 删除需项目名完全匹配，这里直接传入以走通链路
    await ProjectService.Delete(p.projectId, p.name)
    await refresh()
  } catch (e) {
    err.value = String(e)
  }
}

onMounted(async () => {
  await refresh()
  ffmpeg.value = await SystemService.FfmpegStatus()
  // 依赖状态是异步探测的，完成后经全局事件回填
  Events.On('app:ffmpeg', (ev: any) => { ffmpeg.value = ev.data })
})
</script>

<template>
  <div class="shell">
    <aside>
      <div class="brand">
        <div class="mark">话</div>
        <div>
          <div class="name">话本工厂</div>
          <div class="wordmark mono">HUABEN FACTORY</div>
        </div>
      </div>
      <div class="env">
        <div class="env-title">运行环境</div>
        <div class="env-row">
          <span class="dot" :class="ffmpeg?.found ? 'ok' : 'warn'"></span>
          <span>{{ ffmpeg?.found ? ffmpeg.version?.slice(0, 24) : 'FFmpeg 未就绪' }}</span>
        </div>
        <div class="ver mono">0.1.0 · Wails 3</div>
      </div>
    </aside>

    <main>
      <h1>项目</h1>
      <p class="sub">一个项目就是一部剧集，其下容纳若干故事，每个故事产出一条成片</p>

      <div class="create">
        <input v-model="newName" placeholder="新建剧集，例如：科普系列" @keyup.enter="create" />
        <button class="primary" :disabled="!newName.trim() || busy" @click="create">新建项目</button>
      </div>
      <p v-if="err" class="err">{{ err }}</p>

      <div v-if="!projects.length" class="empty">尚无项目 · 新建一个开始创作</div>
      <div v-else class="grid">
        <div v-for="p in projects" :key="p.projectId" class="card">
          <div class="row">
            <span class="title">{{ p.name }}</span>
            <span class="del" @click="remove(p)">删除</span>
          </div>
          <div class="meta mono">故事 {{ p.stats.stories }} · 成片 {{ p.stats.withVideo }}</div>
          <div class="path mono">{{ p.workDir }}</div>
          <div class="time mono">更新于 {{ p.updatedAt }}</div>
        </div>
      </div>
    </main>
  </div>
</template>

<style scoped>
.shell { display: flex; height: 100%; }
aside {
  width: var(--sidebar); flex: none; background: var(--surface);
  border-right: 1px solid var(--line); display: flex; flex-direction: column;
  justify-content: space-between; padding: 26px 24px;
}
.brand { display: flex; gap: 12px; align-items: center; }
.mark {
  width: 26px; height: 26px; border-radius: 7px; background: var(--accent);
  display: grid; place-items: center; font-size: 14px; font-weight: 700; color: #fff;
}
.name { font-size: 15px; font-weight: 600; }
.wordmark { font-size: 9px; color: var(--fg-3); letter-spacing: 1.4px; }
.env { border-top: 1px solid var(--line); padding-top: 16px; }
.env-title { font-size: 11px; color: var(--fg-3); font-weight: 600; letter-spacing: 1px; }
.env-row { display: flex; align-items: center; gap: 10px; margin-top: 10px; font-size: 12px; color: var(--fg-2); }
.dot { width: 7px; height: 7px; border-radius: 50%; }
.dot.ok { background: var(--ok); }
.dot.warn { background: var(--warn); }
.ver { font-size: 11px; color: var(--fg-3); margin-top: 10px; }

main { flex: 1; padding: 32px; overflow: auto; }
h1 { font-size: 22px; font-weight: 600; margin: 0; }
.sub { font-size: 13px; color: var(--fg-3); margin: 10px 0 24px; }
.create { display: flex; gap: 12px; max-width: 560px; }
.err { color: var(--err); font-size: 12px; margin-top: 12px; }
.empty {
  margin-top: 32px; padding: 48px; text-align: center; color: var(--fg-3);
  border: 1px solid var(--line-hi); border-radius: var(--r-card);
}
.grid { margin-top: 24px; display: grid; grid-template-columns: repeat(auto-fill, minmax(300px, 1fr)); gap: 24px; }
.card { background: var(--card); border: 1px solid var(--line); border-radius: var(--r-card); padding: 20px; }
.row { display: flex; justify-content: space-between; align-items: baseline; }
.title { font-size: 16px; font-weight: 500; }
.del { font-size: 11px; color: var(--fg-3); cursor: pointer; }
.del:hover { color: var(--err); }
.meta { font-size: 12px; color: var(--fg-2); margin-top: 14px; }
.path { font-size: 11px; color: var(--fg-3); margin-top: 8px; word-break: break-all; }
.time { font-size: 11px; color: var(--fg-3); margin-top: 14px; padding-top: 12px; border-top: 1px solid var(--line); }
</style>
