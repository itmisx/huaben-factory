<script setup lang="ts">
// 文件夹图标。形状**不随开合变化**——开合由左侧的箭头表达。
// 先前用「闭合文件夹 / 倾倒的文件夹」两种形状来表示状态，折叠态的轮廓
// 与展开态差异过大，反而读不出这是同一类对象。
</script>

<template>
  <svg class="folder" viewBox="0 0 16 16" width="15" height="15" aria-hidden="true">
    <g fill="none" stroke="currentColor" stroke-width="1.2" stroke-linejoin="round">
      <path
        d="M2 12.6V4.4c0-.6.5-1.1 1.1-1.1h3.2c.35 0 .68.16.89.44l.72.96h5.0c.6 0 1.1.5 1.1 1.1v6.8c0 .6-.5 1.1-1.1 1.1H3.1c-.6 0-1.1-.5-1.1-1.1Z"
      />
      <!-- 盖沿：一条横线足以让它读作「文件夹」而非普通方框 -->
      <path d="M2 6.5h12" stroke-linecap="round" />
    </g>
  </svg>
</template>

<style scoped>
.folder { flex: none; color: var(--fg-3); transition: color .12s; }
</style>
