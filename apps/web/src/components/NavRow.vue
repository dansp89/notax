<script setup lang="ts">
import type { RouteLocationRaw } from 'vue-router'
import AppIcon, { type IconName } from './AppIcon.vue'

defineProps<{ to: RouteLocationRaw; icon: IconName; title: string; text?: string }>()
</script>

<template>
  <RouterLink :to="to" class="flex min-h-16 items-center gap-4 px-4 py-3 transition active:bg-line/40 hover:bg-line/25 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-brand">
    <span class="grid size-10 shrink-0 place-items-center rounded-xl bg-brand/12 text-brand"><AppIcon :name="icon" /></span>
    <span class="min-w-0 flex-1">
      <span class="block font-medium">{{ title }}</span>
      <span v-if="text" class="block text-sm text-muted">{{ text }}</span>
    </span>
    <AppIcon name="next" class="!size-5 text-muted" />
  </RouterLink>
</template>
