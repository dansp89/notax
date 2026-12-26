<script setup lang="ts">
withDefaults(defineProps<{ tone?: 'brand' | 'neutral' | 'danger' }>(), { tone: 'neutral' })
</script>

<template>
  <span
    class="inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-semibold whitespace-nowrap"
    :class="{ 'bg-brand/12 text-brand': tone === 'brand', 'bg-line/70 text-muted': tone === 'neutral', 'bg-danger/10 text-danger': tone === 'danger' }"
  >
    <slot />
  </span>
</template>
