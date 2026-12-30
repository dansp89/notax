<script setup lang="ts">
import { computed, onMounted, watch } from 'vue'
import { UiAlert, UiButton } from '@notax/ui'
import LoadingShimmer from '../../components/LoadingShimmer.vue'
import AppIcon from '../../components/AppIcon.vue'
import ListSection from '../../components/ListSection.vue'
import PageIntro from '../../components/PageIntro.vue'
import StatusPill from '../../components/StatusPill.vue'
import type { FiscalPeriod } from '../../lib/api'
import { countNotes, competenceTitle, formatMoney } from '../../lib/labels'
import { usePagedList } from '../../lib/usePagedList'
import { prefetchPeriods } from '../../lib/warm'

const { items, cursor, state, reload, more } = usePagedList<FiscalPeriod>(() => '/fiscal-periods')
onMounted(reload)
/** O que pede ação vem antes. Um mês aberto que ficou sem notas não aparece. */
const groups = computed(() =>
  [
    { title: 'Fechados, com notas novas', items: items.value.filter((p) => p.changedAfterClosing), pill: 'Refazer', tone: 'warning' as const },
    { title: 'Em fechamento', items: items.value.filter((p) => p.status === 'closing'), pill: 'Gerando', tone: 'info' as const },
    { title: 'Abertos', items: items.value.filter((p) => p.status === 'open' && p.documentCount), pill: 'Aberto', tone: 'neutral' as const },
    { title: 'Fechados', items: items.value.filter((p) => p.status === 'closed' && !p.changedAfterClosing), pill: 'Fechado', tone: 'success' as const },
  ].filter((g) => g.items.length),
)
watch(groups, (list) => prefetchPeriods(list.flatMap((g) => g.items)))
</script>

<template>
  <div class="grid grid-cols-1 gap-5">
    <PageIntro text="Confira as notas de cada mês e feche-o para gerar o pacote do contador." />
    <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
    <LoadingShimmer v-if="!state.loaded && !state.error" kind="rows" :count="6" />
    <UiAlert v-if="state.loaded && !groups.length && !cursor && !state.error">
      Os meses aparecem aqui quando há notas.
      <RouterLink :to="{ name: 'capture' }" class="font-medium text-brand underline">Capturar a primeira</RouterLink>
    </UiAlert>
    <ListSection v-for="g in groups" :key="g.title" :title="g.title" :count="g.items.length">
      <li v-for="p in g.items" :key="p.id">
        <RouterLink
          :to="{ name: 'period', params: { id: p.id } }"
          class="flex min-h-18 items-center gap-4 px-4 py-3 transition active:bg-line/40 hover:bg-line/25 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-brand"
        >
          <span class="min-w-0 flex-1">
            <span class="block font-semibold tabular-nums">{{ competenceTitle(p.competence) }}</span>
            <span class="block text-sm text-muted">{{ countNotes(p.documentCount) }}</span>
          </span>
          <span class="flex flex-col items-end gap-1">
            <span class="font-semibold tabular-nums">{{ formatMoney(p.totalAmount) }}</span>
            <StatusPill :tone="g.tone">{{ g.pill }}</StatusPill>
          </span>
          <AppIcon name="next" class="!size-5 text-muted" />
        </RouterLink>
      </li>
    </ListSection>
    <UiButton v-if="cursor || (state.error && !state.loaded)" variant="secondary" class="justify-self-start" :busy="state.busy" @click="state.loaded ? more() : reload()">
      {{ state.loaded ? 'Carregar mais' : 'Tentar novamente' }}
    </UiButton>
  </div>
</template>
