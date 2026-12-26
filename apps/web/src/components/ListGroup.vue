<script setup lang="ts">
withDefaults(defineProps<{ tag?: 'ul' | 'div' }>(), { tag: 'div' })
</script>

<template>
  <component :is="tag" class="divide-y divide-line overflow-hidden rounded-2xl bg-surface shadow-card"><slot /></component>
</template>
