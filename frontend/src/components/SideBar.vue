<script setup lang="ts">
import StatusDot from './StatusDot.vue'
import { storyStatus } from '../lib/format'
import {
  nav, projects, ffmpeg, appInfo, expanded,
  goProjects, goStories, goWorkbench, goSettings,
} from '../lib/store'

const emit = defineEmits<{ newProject: [] }>()

function toggle(id: string) {
  expanded[id] = !expanded[id]
}

/** 章节序号补零：与设计稿一致，用等宽字体承载「机器产出的确定值」。 */
function ep(n: number) {
  return String(n).padStart(2, '0')
}
</script>

<template>
  <aside>
    <div class="brand" @click="goProjects">
      <div class="mark">话</div>
      <div>
        <div class="name">话本工厂</div>
        <div class="latin mono">HUABEN FACTORY</div>
      </div>
    </div>

    <div class="tree">
      <div class="tree-head">
        <span>项目</span>
        <button class="add" title="新建项目" @click="emit('newProject')">+</button>
      </div>

      <p v-if="!projects.length" class="empty note">尚无项目</p>

      <template v-for="p in projects" :key="p.projectId">
        <div
          class="row project"
          :class="{ active: nav.view === 'stories' && nav.projectId === p.projectId }"
          @click="goStories(p.projectId)"
        >
          <button class="caret" :class="{ open: expanded[p.projectId] }" @click.stop="toggle(p.projectId)">▸</button>
          <span class="label">{{ p.name }}</span>
          <span class="count mono">{{ p.stats.stories }}</span>
        </div>

        <template v-if="expanded[p.projectId]">
          <div
            v-for="s in p.stories ?? []"
            :key="s.storyId"
            class="row story"
            :class="{ active: nav.view === 'workbench' && nav.storyId === s.storyId }"
            @click="goWorkbench(p.projectId, s.storyId)"
          >
            <span class="ep mono">{{ ep(s.episode) }}</span>
            <span class="label">{{ s.title }}</span>
            <StatusDot :tone="storyStatus(s.status).tone" />
          </div>
          <div v-if="!(p.stories ?? []).length" class="row hint note">该项目下尚无故事</div>
        </template>
      </template>
    </div>

    <footer>
      <div
        class="row settings"
        :class="{ active: nav.view === 'settings' }"
        @click="goSettings"
      >偏好设置</div>

      <div class="env">
        <div class="env-title note">运行环境</div>
        <div class="env-row">
          <StatusDot :tone="ffmpeg?.found ? 'ok' : 'err'" />
          <span class="mono">{{ ffmpeg?.found ? `FFmpeg ${ffmpeg.version || ''}`.trim() : 'FFmpeg 未就绪' }}</span>
        </div>
        <div class="note mono">{{ appInfo?.version }} · Wails 3</div>
      </div>
    </footer>
  </aside>
</template>

<style scoped>
aside {
  width: var(--sidebar); flex: none;
  background: var(--surface); border-right: 1px solid var(--line);
  display: flex; flex-direction: column;
}

.brand { display: flex; gap: 10px; align-items: center; padding: 18px 16px; cursor: pointer; }
.mark {
  width: 30px; height: 30px; flex: none; border-radius: 8px;
  background: var(--accent); color: #fff;
  display: grid; place-items: center; font-size: 15px; font-weight: 600;
}
.name { font-size: 15px; font-weight: 600; }
.latin { font-size: 9px; color: var(--fg-3); letter-spacing: 1px; }

.tree { flex: 1; overflow-y: auto; padding: 6px 8px; }
.tree-head {
  display: flex; align-items: center; justify-content: space-between;
  padding: 6px 8px 8px; font-size: 12px; color: var(--fg-2);
}
.add {
  height: 20px; width: 20px; padding: 0; font-size: 15px; line-height: 1;
  background: transparent; border: none; color: var(--fg-2); border-radius: 4px;
}
.add:hover { background: var(--card-hi); color: var(--fg); }
.empty { padding: 8px; }

.row {
  display: flex; align-items: center; gap: 8px;
  height: 30px; padding: 0 8px; border-radius: var(--r-ctl);
  cursor: pointer; font-size: 13px;
  border-left: 3px solid transparent;
}
.row:hover { background: var(--card-hi); }
/* 选中项：底色 + 左侧强调竖条，与设计稿一致 */
.row.active { background: var(--card-hi); border-left-color: var(--accent); }
.row .label { flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.row.hint { cursor: default; padding-left: 34px; }
.row.hint:hover { background: transparent; }

.caret {
  height: 16px; width: 16px; padding: 0; border: none; background: transparent;
  color: var(--fg-3); font-size: 10px; line-height: 1;
  transition: transform .12s;
}
.caret.open { transform: rotate(90deg); }
.count { font-size: 11px; color: var(--fg-3); }
.story { padding-left: 18px; }
.ep { font-size: 10px; color: var(--fg-3); width: 14px; flex: none; }

footer { border-top: 1px solid var(--line); padding: 10px 8px 14px; }
.settings { height: 34px; }
.env { padding: 12px 11px 0; margin-top: 8px; border-top: 1px solid var(--line); }
.env-title { margin-bottom: 6px; }
.env-row { display: flex; align-items: center; gap: 7px; font-size: 12px; margin-bottom: 4px; }
</style>
