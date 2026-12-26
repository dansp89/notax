<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { UiAlert, UiButton, UiCard } from '@notax/ui'
import { api, type DocumentSummary, type Page } from '../../lib/api'
import { formatCompetence, formatDate, formatMoney, issuerLabel } from '../../lib/labels'
import { useAction } from '../../lib/useAction'
import StatusText from './StatusText.vue'

const items = ref<DocumentSummary[]>([])
const cursor = ref<string | null>(null)
const loaded = ref(false)
const { state, run } = useAction()

const load = () =>
  run(async () => {
    const page = await api<Page<DocumentSummary>>('GET', `/nfce/documents${cursor.value ? `?cursor=${cursor.value}` : ''}`)
    items.value.push(...page.items)
    cursor.value = page.nextCursor
    loaded.value = true
  })
onMounted(load)
</script>

<template>
  <div class="grid grid-cols-1 gap-5">
    <h1 class="text-2xl font-bold">Cupons</h1>
    <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
    <UiAlert v-if="loaded && !items.length">
      Nenhuma nota neste workspace.
      <RouterLink :to="{ name: 'capture' }" class="font-medium text-brand underline">Capturar a primeira</RouterLink>
    </UiAlert>
    <UiCard v-if="items.length">
      <ul class="-my-2 divide-y divide-line">
        <li v-for="d in items" :key="d.id">
          <RouterLink
            :to="{ name: 'document', params: { id: d.id } }"
            class="flex items-center justify-between gap-4 py-3 focus-visible:outline-2 focus-visible:outline-brand"
          >
            <div class="min-w-0">
              <p class="truncate font-medium">{{ issuerLabel(d) }}</p>
              <p class="text-sm text-muted">Nº {{ d.number }} · {{ d.issueDate ? formatDate(d.issueDate) : formatCompetence(d.competence) }}</p>
            </div>
            <div class="shrink-0 text-right">
              <p class="font-medium tabular-nums">{{ d.totalAmount ? formatMoney(d.totalAmount) : 'Sem valor' }}</p>
              <StatusText :document="d" />
            </div>
          </RouterLink>
        </li>
      </ul>
    </UiCard>
    <UiButton v-if="cursor || (state.error && !loaded)" variant="secondary" class="justify-self-start" :busy="state.busy" @click="load">
      {{ loaded ? 'Carregar mais' : 'Tentar novamente' }}
    </UiButton>
  </div>
</template>
