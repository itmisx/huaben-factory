<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { Events, Window } from '@wailsio/runtime'

// 最大化与还原共用一个键，图标要跟着状态变。
const maximised = ref(false)

async function sync() {
  try {
    maximised.value = await Window.IsMaximised()
  } catch {
    // 取不到就维持原状：图标错一帧远好过整条标题栏因异常渲染不出来，
    // 那会让窗口彻底关不掉。
  }
}

async function toggle() {
  await Window.ToggleMaximise()
  // ToggleMaximise 返回时窗口状态未必已经落定，靠事件回来的那次为准
  sync()
}

// 双击拖动区是 Windows 上最大化/还原的惯用手势，系统标题栏没了就得自己接。
// 事件挂在 document 上而不是拖动带元素上：拖动带被拆成了侧栏与主区两截
// （见 SideBar.vue 与 App.vue），逐个挂容易漏掉一截。
function onDblClick(e: MouseEvent) {
  const el = e.target as HTMLElement | null
  if (!el) return
  if (getComputedStyle(el).getPropertyValue('--wails-draggable').trim() !== 'drag') return
  toggle()
}

// 贴边分屏、Win+↑、双击窗口边框都会改变最大化状态，而这些都不经过上面的 toggle()。
//
// 不订阅 WindowDidResize：它在拖动缩放时逐帧触发，那会变成每帧一次
// IsMaximised() 的进程间往返。这两个事件恰好对应 WM_SIZE 的
// SIZE_MAXIMIZED / SIZE_RESTORED，不多不少。
const WATCHED = ['windows:WindowMaximise', 'windows:WindowRestore']

let offs: Array<() => void> = []

onMounted(() => {
  sync()
  offs = WATCHED.map((e) => Events.On(e, sync))
  document.addEventListener('dblclick', onDblClick)
})

onUnmounted(() => {
  offs.forEach((off) => off())
  document.removeEventListener('dblclick', onDblClick)
})
</script>

<template>
  <!-- 三个键自身必须 no-drag：它们坐落在拖动带里，而 --wails-draggable 会继承，
       不声明的话按下去是拖窗口，点不动。 -->
  <div class="controls">
    <button class="wbtn" title="最小化" @click="Window.Minimise()">
      <svg viewBox="0 0 10 10" width="10" height="10" aria-hidden="true">
        <path d="M0 5h10" stroke="currentColor" stroke-width="1" />
      </svg>
    </button>

    <button class="wbtn" :title="maximised ? '向下还原' : '最大化'" @click="toggle">
      <!-- 还原态画成两个错开的方框，与 Windows 自带的一致 -->
      <svg v-if="maximised" viewBox="0 0 10 10" width="10" height="10" aria-hidden="true">
        <path d="M2.5 2.5V0.5h7v7h-2" fill="none" stroke="currentColor" stroke-width="1" />
        <rect x="0.5" y="2.5" width="7" height="7" fill="none" stroke="currentColor" stroke-width="1" />
      </svg>
      <svg v-else viewBox="0 0 10 10" width="10" height="10" aria-hidden="true">
        <rect x="0.5" y="0.5" width="9" height="9" fill="none" stroke="currentColor" stroke-width="1" />
      </svg>
    </button>

    <button class="wbtn close" title="关闭" @click="Window.Close()">
      <svg viewBox="0 0 10 10" width="10" height="10" aria-hidden="true">
        <path d="M0 0l10 10M10 0L0 10" stroke="currentColor" stroke-width="1" />
      </svg>
    </button>
  </div>
</template>

<style scoped>
/* 整条覆盖主区顶部，而不只是三个按钮那一小块：
   Windows 去掉边框后，窗口只剩侧栏那 232px 可拖，太窄。左边界让开侧栏，
   因为那半截由 SideBar.vue 的 .titlebar-drag 负责（它跟着侧栏一起是 --surface 色）。

   必须是不透明的：.main 自身滚动，而 padding-top 让出的空带属于滚动内容，
   内容会从下方滚进来——透明的话正文会从三个按钮底下穿过去。 */
.controls {
  position: fixed; top: 0; left: var(--sidebar); right: 0; z-index: 90;
  height: var(--titlebar-inset);
  display: flex; justify-content: flex-end;
  background: var(--bg);
  --wails-draggable: drag;
}

/* 46×32 是 Windows 自带标题栏按钮的尺寸，照抄以免手感突兀。
   直角、无内边距、贴齐窗口右上角，同样是系统的做法。 */
.wbtn {
  width: 46px; height: 100%; padding: 0; flex: none;
  display: grid; place-items: center;
  background: transparent; border: none; border-radius: 0;
  color: var(--fg-2);
  --wails-draggable: no-drag;
}
.wbtn:hover { background: var(--card-hi); color: var(--fg); }
.wbtn:active { background: var(--line); }
/* 关闭键的红是 Windows 的 #C42B1C，不用主题色——它在这里是「危险」而非「品牌」 */
.close:hover { background: #C42B1C; color: #fff; }
.close:active { background: #B02419; color: #fff; }
</style>
