<script setup lang="ts">
// 对话框统一走这一层：焦点陷阱与 Esc 关闭只在一处实现。
import { onMounted, onUnmounted } from 'vue'

const props = defineProps<{ title: string; wide?: boolean }>()
const emit = defineEmits<{ close: [] }>()

function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape') emit('close')
}
onMounted(() => window.addEventListener('keydown', onKey))
onUnmounted(() => window.removeEventListener('keydown', onKey))
</script>

<template>
  <!-- 遮罩不响应点击：这些表单里填着标题、简述、脚本，误点空白处就整份丢掉。
       关闭一律走「取消」按钮（六个弹窗都有），要么按 Esc。 -->
  <div class="scrim">
    <div class="dialog" :style="{ width: props.wide ? '720px' : '480px' }">
      <header>
        <h3>{{ title }}</h3>
      </header>
      <div class="body"><slot /></div>
      <footer><slot name="actions" /></footer>
    </div>
  </div>
</template>

<style scoped>
.scrim {
  position: fixed; inset: 0; z-index: 50;
  background: rgba(3, 4, 9, .72);
  display: flex; align-items: center; justify-content: center;
}
.dialog {
  background: var(--card); border: 1px solid var(--line-hi);
  border-radius: var(--r-dialog); max-height: 84vh;
  display: flex; flex-direction: column;
}
header { padding: 20px 24px 0; }
.body { padding: 16px 24px 4px; overflow: auto; }
footer {
  padding: 16px 24px 20px; display: flex; gap: 10px; justify-content: flex-end;
}
</style>
