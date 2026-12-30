<script setup lang="ts">
import AppIcon, { type IconName } from './AppIcon.vue'

defineProps<{ icon: IconName; label: string; tone?: 'danger' | 'brand' }>()
const tones = { danger: 'text-danger hover:bg-danger/10', brand: 'text-brand hover:bg-line/50' }
</script>

<template>
  <button
    type="button"
    :aria-label="label"
    :title="label"
    class="grid size-11 shrink-0 place-items-center rounded-full transition active:scale-90 focus-visible:outline-2 focus-visible:outline-brand disabled:cursor-not-allowed disabled:opacity-40"
    :class="tone ? tones[tone] : 'text-ink hover:bg-line/50'"
  >
    <AppIcon :name="icon" />
  </button>
</template>
