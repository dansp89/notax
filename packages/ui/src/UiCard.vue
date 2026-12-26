<script setup lang="ts">
defineProps<{ title?: string }>()
</script>

<template>
  <section class="rounded-xl border border-line bg-surface p-5">
    <h2 v-if="title" class="mb-4 text-base font-semibold text-ink">{{ title }}</h2>
    <slot />
  </section>
</template>
