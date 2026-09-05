<script setup lang="ts">
import { ref } from 'vue'
import FolderIcon from './FolderIcon.vue'
import TreeChevron from './TreeChevron.vue'
import RowMenu from './RowMenu.vue'
import StatusDot from './StatusDot.vue'
import type { ProjectView } from '../../bindings/huaben-factory/internal/services/models'
import type { StorySummary } from '../../bindings/huaben-factory/internal/model/models'
import {
  openProjectCreate, openProjectEdit, openProjectDelete,
  openStoryCreate, openStoryRename, openStoryDelete,
} from '../lib/dialogs'
import { storyStatus } from '../lib/format'
import {
  nav, projects, expanded,
  goProjects, goWorkbench, goSettings, toggleProject,
} from '../lib/store'

// 菜单展开时要把该行的操作按钮钉住，否则鼠标一移到弹层上，
// 行的 hover 就失效、按钮消失，看起来像菜单凭空浮着。
const menuOpenOn = ref('')
const storyMenuOpenOn = ref('')

const RENAME_DELETE = [
  { key: 'rename', label: '重命名' },
  { key: 'delete', label: '删除', danger: true },
]

function onMenu(p: ProjectView, key: string) {
  if (key === 'rename') openProjectEdit(p)
  else if (key === 'delete') openProjectDelete(p)
}

function onStoryMenu(projectId: string, st: StorySummary, key: string) {
  if (key === 'rename') openStoryRename(projectId, st)
  else if (key === 'delete') openStoryDelete(projectId, st)
}

/** 章节序号补零：与设计稿一致，用等宽字体承载「机器产出的确定值」。 */
function ep(n: number) {
  return String(n).padStart(2, '0')
}
</script>

<template>
  <aside>
    <!-- 合并系统标题栏后腾出的空带：左上角放红黄绿三个按钮，整条同时可拖窗。
         做成独立元素而不是给 .brand 加 padding——品牌区本身可点（回到项目列表），
         既能点又能拖会互相干扰。非 macOS 上高度为 0，等于不存在。 -->
    <div class="titlebar-drag" />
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
        <button class="add" title="新建项目" @click="openProjectCreate">+</button>
      </div>

      <p v-if="!projects.length" class="empty note">尚无项目</p>

      <template v-for="p in projects" :key="p.projectId">
        <div
          class="row project"
          :class="{ active: nav.view === 'stories' && nav.projectId === p.projectId }"
          @click="toggleProject(p.projectId)"
        >
          <TreeChevron :open="!!expanded[p.projectId]" />
          <FolderIcon />
          <span class="label">{{ p.name }}</span>
          <div class="actions" :class="{ pinned: menuOpenOn === p.projectId }" @click.stop>
            <RowMenu
              :items="RENAME_DELETE"
              @select="onMenu(p, $event)"
              @open-change="menuOpenOn = $event ? p.projectId : ''"
            />
            <button class="add-story" title="新建故事" @click="openStoryCreate(p.projectId)">+</button>
          </div>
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
            <!-- 状态点与「⋯」共用同一个定宽槽位：换成绝对定位会有 hover 抖动，
                 各占一格又要多挤 15px，而侧栏只有 232px -->
            <div class="trail" :class="{ pinned: storyMenuOpenOn === s.storyId }" @click.stop>
              <StatusDot class="slot" :tone="storyStatus(s.status).tone" />
              <div class="slot menu-slot">
                <RowMenu
                  :items="RENAME_DELETE"
                  @select="onStoryMenu(p.projectId, s, $event)"
                  @open-change="storyMenuOpenOn = $event ? s.storyId : ''"
                />
              </div>
            </div>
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
      >
        <svg class="gear" viewBox="0 0 24 24" width="17" height="17" aria-hidden="true">
          <path
            d="M12 15.5a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7Z"
            fill="none" stroke="currentColor" stroke-width="1.6"
          />
          <path
            d="M19.4 13a7.9 7.9 0 0 0 0-2l2-1.5-2-3.4-2.4 1a7.7 7.7 0 0 0-1.7-1l-.4-2.6h-4l-.4 2.6a7.7 7.7 0 0 0-1.7 1l-2.4-1-2 3.4L6.6 11a7.9 7.9 0 0 0 0 2l-2 1.5 2 3.4 2.4-1c.5.4 1.1.8 1.7 1l.4 2.6h4l.4-2.6c.6-.2 1.2-.6 1.7-1l2.4 1 2-3.4-2-1.5Z"
            fill="none" stroke="currentColor" stroke-width="1.6"
            stroke-linejoin="round"
          />
        </svg>
        <span>应用设置</span>
      </div>
    </footer>
  </aside>
</template>

<style scoped>
.titlebar-drag {
  height: var(--titlebar-inset); flex: none;
  --wails-draggable: drag;
}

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
  display: flex; align-items: center; gap: 9px;
  padding: 0 8px; border-radius: var(--r-ctl);
  cursor: pointer; font-size: 13px;
}
.row:hover { background: var(--card-hi); }
.row .label { flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.row.hint { cursor: default; padding-left: 41px; height: 26px; }
.row.hint:hover { background: transparent; }
/* 行内操作：默认不占视觉重量，悬停或菜单展开时才出现 */
.actions { display: flex; align-items: center; gap: 2px; opacity: 0; }
.row.project:hover .actions,
.actions.pinned { opacity: 1; }
.add-story {
  height: 22px; width: 22px; padding: 0; flex: none;
  background: transparent; border: none; border-radius: 4px;
  color: var(--fg-3); font-size: 15px; line-height: 1;
}
.add-story:hover { background: var(--line); color: var(--fg); }

/* ── 一级：项目 ──
   一级条目是容器，点击即开合，因此不用左侧强调竖条——那是「当前正在看这一条」
   的记号，属于二级。一级的选中只靠底色与字色提示，让两级的语义不互相冒充。 */
.row.project { height: 34px; margin-top: 2px; gap: 6px; }
.row.project .label { font-weight: 500; }
.row.project:hover .folder,
.row.project:hover .chevron { color: var(--fg-2); }
.row.project.active { background: var(--card-hi); }
.row.project.active .label { color: var(--fg); }
.row.project.active .folder,
.row.project.active .chevron { color: var(--accent); }

/* ── 二级：故事 ──
   左侧 3px 强调竖条 = 当前打开的故事，全树至多一条。 */
/* 缩进对齐到一级的文件夹之下：行内距 8 + 箭头 12 + 间距 6 = 26，
   减去自身 3px 的强调竖条与 8px 行内距，外边距取 15 */
.row.story {
  height: 30px; margin-left: 15px; padding-left: 8px;
  border-left: 3px solid transparent;
}
.row.story.active { background: var(--card-hi); border-left-color: var(--accent); }
.ep { font-size: 10px; color: var(--fg-3); width: 14px; flex: none; }

/* 定宽槽位，两个子元素叠在同一格：默认显示状态点，悬停或菜单展开时换成「⋯」 */
.trail { display: grid; width: 22px; flex: none; place-items: center; }
.slot { grid-area: 1 / 1; }
/* 状态点纯装饰，永不接收点击。
   两个 slot 叠在同一格里，而 opacity<1 会建立层叠上下文——透明的状态点因此
   反而画在按钮**上面**，把「⋯」的点击整个吃掉：看得见、点不动。
   隐藏态的 menu-slot 同理，不能去截本该落在整行上的点击。 */
.slot:not(.menu-slot) { pointer-events: none; }
.menu-slot { opacity: 0; pointer-events: none; }
.row.story:hover .slot:not(.menu-slot),
.trail.pinned .slot:not(.menu-slot) { opacity: 0; }
.row.story:hover .menu-slot,
.trail.pinned .menu-slot { opacity: 1; pointer-events: auto; }
.row.story.active .ep { color: var(--accent); }

footer { border-top: 1px solid var(--line); padding: 10px 8px; }
.settings { height: 36px; padding: 0 11px; color: var(--fg-2); }
.settings:hover { color: var(--fg); }
.settings.active { background: var(--card-hi); color: var(--fg); }
.gear { flex: none; }
</style>
