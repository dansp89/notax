<script setup lang="ts">
withDefaults(defineProps<{ tone?: 'info' | 'success' | 'warning' | 'error' }>(), { tone: 'info' })

const icons = {
  info: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM12 11v5.5M12 7.5v.01',
  success: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM8 12.5l2.7 2.7L16 9.5',
  warning: 'M12 3.5 2.5 20h19zM12 10v4.5M12 17.2v.01',
  error: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM9 9l6 6M15 9l-6 6',
}
const boxes = {
  info: 'border-info/40 bg-info/10',
  success: 'border-success/40 bg-success/10',
  warning: 'border-warning/40 bg-warning/10',
  error: 'border-danger/40 bg-danger/10',
}
const colors = { info: 'text-info', success: 'text-success', warning: 'text-warning', error: 'text-danger' }
</script>

<template>
  <div :role="tone === 'error' ? 'alert' : 'status'" class="flex items-start gap-3 rounded-2xl border px-4 py-3 text-sm text-ink" :class="boxes[tone]">
    <svg viewBox="0 0 24 24" class="size-5 shrink-0" :class="colors[tone]" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path :d="icons[tone]" /></svg>
    <div class="min-w-0 flex-1"><slot /></div>
  </div>
</template>
