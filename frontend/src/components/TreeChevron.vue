<script setup lang="ts">
// 树的开合箭头。它是状态指示，不单独承担点击——整行都是开合开关，
// 只让 12px 的箭头可点会让命中区域小得难用。
defineProps<{ open: boolean }>()
</script>

<template>
  <svg
    class="chevron" :class="{ open }" viewBox="0 0 12 12"
    width="12" height="12" aria-hidden="true"
  >
    <path
      d="M4.5 2.5 8 6l-3.5 3.5" fill="none" stroke="currentColor"
      stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"
    />
  </svg>
</template>

<style scoped>
.chevron {
  flex: none; color: var(--fg-3);
  transition: transform .13s ease, color .12s;
}
.chevron.open { transform: rotate(90deg); }
</style>
