<script setup lang="ts">
import { useId } from 'vue'
import ListGroup from './ListGroup.vue'

/** Grupo de linhas com título e quantidade. */
defineProps<{ title: string; count?: number }>()
const id = useId()
</script>

<template>
  <section :aria-labelledby="id">
    <div class="mb-2 flex min-h-8 items-center justify-between gap-4 px-1">
      <h2 :id="id" class="text-sm font-semibold text-muted">{{ title }}<span v-if="count" class="ml-1.5 font-normal tabular-nums">{{ count }}</span></h2>
      <slot name="action" />
    </div>
    <ListGroup tag="ul"><slot /></ListGroup>
  </section>
</template>
