<script lang="ts">
import type { Component } from 'vue'

export interface Panel {
  /** Vai para o endereço da página. */
  id: string
  label: string
  /** Subabas. Quando existem, os cartões são os delas. */
  panels?: Panel[]
  /** Cartões exibidos, de cima para baixo. */
  cards?: { is: Component; props?: Record<string, unknown> }[]
}

/** Endereço antigo ou sem permissão cai na primeira opção, em vez de uma página vazia. */
export function pick<T extends { id: string }>(items: T[], id: string | undefined): T {
  return items.find((i) => i.id === id) ?? items[0]!
}
</script>
<script setup lang="ts">
defineProps<{ cards?: Panel['cards'] }>()
</script>

<template>
  <div class="grid grid-cols-1 gap-5">
    <component :is="c.is" v-for="(c, i) in cards" :key="i" v-bind="c.props" />
  </div>
</template>
