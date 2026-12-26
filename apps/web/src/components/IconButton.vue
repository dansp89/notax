<script setup lang="ts">
import AppIcon, { type IconName } from './AppIcon.vue'

defineProps<{ icon: IconName; label: string }>()
</script>

<template>
  <button
    type="button"
    :aria-label="label"
    :title="label"
    class="grid size-11 shrink-0 place-items-center rounded-full text-ink transition active:scale-90 hover:bg-line/50 focus-visible:outline-2 focus-visible:outline-brand"
  >
    <AppIcon :name="icon" />
  </button>
</template>
