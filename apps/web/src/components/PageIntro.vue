<script setup lang="ts">
import type { RouteLocationRaw } from 'vue-router'
import AppIcon from './AppIcon.vue'

/** Diz para que serve a página e traz a ação principal dela. */
defineProps<{ text: string; to?: RouteLocationRaw; action?: string }>()
</script>

<template>
  <div class="flex flex-wrap items-center justify-between gap-x-6 gap-y-3 px-1">
    <p class="min-w-0 flex-1 basis-64 text-sm text-muted">{{ text }}</p>
    <RouterLink
      v-if="to"
      :to="to"
      class="inline-flex min-h-12 items-center gap-2 rounded-xl bg-brand pr-5 pl-4 font-semibold text-on-brand transition active:scale-[.97] hover:bg-brand-strong focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand"
    >
      <AppIcon name="plus" class="!size-5" />{{ action }}
    </RouterLink>
  </div>
</template>
