<script setup lang="ts">
defineProps<{ title?: string }>()
</script>

<template>
  <section class="rounded-2xl bg-surface p-5 shadow-card">
    <h2 v-if="title" class="mb-4 text-base font-semibold text-ink">{{ title }}</h2>
    <slot />
  </section>
</template>
