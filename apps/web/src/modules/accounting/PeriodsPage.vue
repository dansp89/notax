<script setup lang="ts">
import { onMounted } from 'vue'
import { UiAlert, UiButton, UiCard } from '@notax/ui'
import type { FiscalPeriod } from '../../lib/api'
import { countNotes, formatCompetence, formatMoney } from '../../lib/labels'
import { usePagedList } from '../../lib/usePagedList'

const { items, cursor, state, reload, more } = usePagedList<FiscalPeriod>(() => '/fiscal-periods')
onMounted(reload)
</script>

<template>
  <div class="grid grid-cols-1 gap-5">
    <header>
      <h1 class="text-2xl font-bold">Fechamentos</h1>
      <p class="mt-1 text-sm text-muted">Confira as notas de cada mês e gere o pacote para a contabilidade.</p>
    </header>
    <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
    <UiAlert v-if="state.loaded && !items.length && !state.error">
      Os meses aparecem aqui quando há notas.
      <RouterLink :to="{ name: 'capture' }" class="font-medium text-brand underline">Capturar a primeira</RouterLink>
    </UiAlert>
    <UiCard v-if="items.length" :aria-busy="state.busy">
      <ul class="-my-2 divide-y divide-line">
        <li v-for="p in items" :key="p.id">
          <RouterLink
            :to="{ name: 'period', params: { id: p.id } }"
            class="flex items-center justify-between gap-4 py-3 focus-visible:outline-2 focus-visible:outline-brand"
          >
            <div>
              <p class="font-medium tabular-nums">{{ formatCompetence(p.competence) }}</p>
              <p class="text-sm text-muted">{{ countNotes(p.documentCount) }}</p>
            </div>
            <div class="text-right">
              <p class="font-medium tabular-nums">{{ formatMoney(p.totalAmount) }}</p>
              <p v-if="p.changedAfterClosing" class="text-sm text-danger">Fechado, com novidades</p>
              <p v-else class="text-sm" :class="p.status === 'closed' ? 'text-brand' : 'text-muted'">{{ p.status === 'closed' ? 'Fechado' : 'Aberto' }}</p>
            </div>
          </RouterLink>
        </li>
      </ul>
    </UiCard>
    <UiButton v-if="cursor || (state.error && !state.loaded)" variant="secondary" class="justify-self-start" :busy="state.busy" @click="state.loaded ? more() : reload()">
      {{ state.loaded ? 'Carregar mais' : 'Tentar novamente' }}
    </UiButton>
  </div>
</template>
