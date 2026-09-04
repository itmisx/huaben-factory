<script setup lang="ts">
// 文件夹图标：闭合与展开两态。做成内联 SVG 而非图标字体或外部文件——
// 打包后的页面要自包含，且此处只用到两个形状，一个组件比引一套图标库划算。
defineProps<{ open: boolean }>()
</script>

<template>
  <svg class="folder" viewBox="0 0 16 16" width="16" height="16" aria-hidden="true">
    <!-- 闭合：常规文件夹 -->
    <path
      v-if="!open"
      d="M1.5 3.5A1.5 1.5 0 0 1 3 2h3.17a1.5 1.5 0 0 1 1.06.44l.83.83H13a1.5 1.5 0 0 1 1.5 1.5v7A1.5 1.5 0 0 1 13 13.5H3A1.5 1.5 0 0 1 1.5 12z"
      fill="none" stroke="currentColor" stroke-width="1.2" stroke-linejoin="round"
    />
    <!-- 展开：前板向外倾倒，与闭合态在轮廓上一眼可分 -->
    <g v-else fill="none" stroke="currentColor" stroke-width="1.2" stroke-linejoin="round">
      <path d="M1.5 12V3.5A1.5 1.5 0 0 1 3 2h3.17a1.5 1.5 0 0 1 1.06.44l.83.83H13a1.5 1.5 0 0 1 1.5 1.5v1.5" />
      <path d="M1.5 12.2 3.3 6.9a1.2 1.2 0 0 1 1.14-.82h10.06a.6.6 0 0 1 .57.79l-1.7 5.1a1.2 1.2 0 0 1-1.14.82H2.7a1.2 1.2 0 0 1-1.2-1.2z" />
    </g>
  </svg>
</template>

<style scoped>
.folder { flex: none; color: var(--fg-3); transition: color .12s; }
</style>
