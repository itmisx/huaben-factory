<script setup lang="ts">
// 行尾的「⋯」菜单。弹层 teleport 到 body：侧栏是可滚动的窄栏，
// 菜单留在行内会被 overflow 裁掉，也会被后续行盖住。
import { onUnmounted, ref } from 'vue'

export type MenuItem = { key: string; label: string; danger?: boolean }

defineProps<{ items: MenuItem[] }>()
const emit = defineEmits<{ select: [key: string]; openChange: [open: boolean] }>()

const btn = ref<HTMLElement | null>(null)
// 弹层 teleport 到 body，不在 btn 的子树里，必须单独持有它的引用：
// 否则「点击外部关闭」会把点菜单项也算作外部点击，在 mousedown 阶段
// 就把弹层卸载掉，随后的 click 根本不会派发到已脱离文档的菜单项上，
// 表现为菜单一闪而过、点什么都没反应。
const menuEl = ref<HTMLElement | null>(null)
const open = ref(false)
const pos = ref({ top: 0, left: 0 })

function setOpen(v: boolean) {
  open.value = v
  emit('openChange', v)
  if (v) {
    document.addEventListener('mousedown', onOutside, true)
    document.addEventListener('keydown', onKey, true)
  } else {
    document.removeEventListener('mousedown', onOutside, true)
    document.removeEventListener('keydown', onKey, true)
  }
}

function toggle() {
  if (open.value) return setOpen(false)
  const r = btn.value?.getBoundingClientRect()
  if (r) pos.value = { top: r.bottom + 4, left: r.left }
  setOpen(true)
}

function onOutside(e: MouseEvent) {
  const t = e.target as Node
  if (btn.value?.contains(t) || menuEl.value?.contains(t)) return
  setOpen(false)
}
function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape') setOpen(false)
}
function pick(key: string) {
  setOpen(false)
  emit('select', key)
}

onUnmounted(() => setOpen(false))
</script>

<template>
  <button ref="btn" class="trigger" :class="{ on: open }" title="更多操作" @click.stop="toggle">⋯</button>

  <Teleport to="body">
    <div
      v-if="open" ref="menuEl" class="menu"
      :style="{ top: `${pos.top}px`, left: `${pos.left}px` }"
      @click.stop
    >
      <button
        v-for="it in items" :key="it.key"
        class="item" :class="{ danger: it.danger }"
        @click="pick(it.key)"
      >{{ it.label }}</button>
    </div>
  </Teleport>
</template>

<style scoped>
.trigger {
  height: 22px; width: 22px; padding: 0; flex: none;
  background: transparent; border: none; border-radius: 4px;
  color: var(--fg-3); font-size: 14px; line-height: 1;
}
.trigger:hover, .trigger.on { background: var(--line); color: var(--fg); }

.menu {
  position: fixed; z-index: 60; min-width: 132px; padding: 4px;
  background: var(--card); border: 1px solid var(--line-hi);
  border-radius: var(--r-btn);
  box-shadow: 0 8px 24px rgba(0, 0, 0, .45);
  display: flex; flex-direction: column;
}
.item {
  height: 30px; padding: 0 10px; width: 100%;
  background: transparent; border: none; border-radius: var(--r-ctl);
  color: var(--fg); font-size: 13px; text-align: left; justify-content: flex-start;
  display: flex; align-items: center;
}
.item:hover { background: var(--card-hi); }
.item.danger { color: var(--accent); }
.item.danger:hover { background: var(--accent-bg); }
</style>
