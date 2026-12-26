<script setup lang="ts">
withDefaults(defineProps<{ tone?: 'info' | 'error' | 'success' }>(), { tone: 'info' })
</script>

<template>
  <div
    :role="tone === 'error' ? 'alert' : 'status'"
    class="rounded-2xl border px-4 py-3 text-sm"
    :class="{
      'border-line bg-surface text-ink': tone === 'info',
      'border-danger/40 bg-danger/10 text-danger': tone === 'error',
      'border-brand/40 bg-brand/10 text-ink': tone === 'success',
    }"
  >
    <slot />
  </div>
</template>
