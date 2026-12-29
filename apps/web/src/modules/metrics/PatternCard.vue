<script setup lang="ts">
import { computed, ref } from 'vue'
import { UiCard } from '@notax/ui'
import ColumnChart, { type Column } from '../../components/ColumnChart.vue'

/** Soma do período por algo que se repete, como o dia da semana ou a hora. */
const props = defineProps<{ title: string; columns: Column[]; lead: string; notice?: string }>()
const chosen = ref('')
const picked = computed(() => props.columns.find((c) => c.key === chosen.value))
const best = computed(() => props.columns.reduce((max, c) => (c.value > max.value ? c : max), props.columns[0]!))
const reading = computed(() => picked.value ?? best.value)
</script>

<template>
  <UiCard :title="title">
    <template v-if="best.value">
      <ColumnChart v-model="chosen" :columns="columns" :label="title" />
      <p class="mt-3 border-t border-line pt-3 text-sm">
        {{ picked ? '' : `${lead}: ` }}{{ picked ? reading.title : reading.title.replace(/^./, (l) => l.toLowerCase()) }}, com <strong class="font-semibold">{{ reading.amount }}</strong> em {{ reading.note }}
      </p>
    </template>
    <p v-else class="text-sm text-muted">Ainda não há valores para mostrar aqui.</p>
    <p v-if="notice" class="mt-1 text-sm text-muted">{{ notice }}</p>
  </UiCard>
</template>
