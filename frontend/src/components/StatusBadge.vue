<script setup lang="ts">
import type { Tone } from '../lib/format'
defineProps<{ tone: Tone; label: string }>()
</script>

<template>
  <span class="badge" :class="tone">{{ label }}</span>
</template>
