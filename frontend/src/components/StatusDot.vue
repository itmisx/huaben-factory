<script setup lang="ts">
import type { Tone } from '../lib/format'
defineProps<{ tone: Tone }>()
</script>

<template>
  <i class="dot" :class="tone" />
</template>
