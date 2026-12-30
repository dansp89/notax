<script setup lang="ts">
withDefaults(defineProps<{ tone?: 'brand' | 'neutral' | 'success' | 'warning' | 'danger' | 'info' }>(), { tone: 'neutral' })
</script>

<template>
  <span
    class="inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-semibold whitespace-nowrap"
    :class="{ 'bg-brand/12 text-brand': tone === 'brand', 'bg-line/70 text-muted': tone === 'neutral', 'bg-success/12 text-success': tone === 'success', 'bg-warning/12 text-warning': tone === 'warning', 'bg-danger/10 text-danger': tone === 'danger', 'bg-info/12 text-info': tone === 'info' }"
  >
    <slot />
  </span>
</template>
