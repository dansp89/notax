<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { UiAlert, UiButton, UiCard, UiCombobox, UiInput } from '@notax/ui'
import type { DocumentSummary } from '../../lib/api'
import { formatCompetence, formatDate, formatMoney, issuerLabel } from '../../lib/labels'
import { usePagedList } from '../../lib/usePagedList'
import StatusText from './StatusText.vue'

const route = useRoute()
const router = useRouter()
const param = (name: string) => (typeof route.query[name] === 'string' ? route.query[name] : '')
const filters = reactive({ q: param('q'), competence: param('competence'), status: param('status') })
const active = computed(() => Object.fromEntries(Object.entries(filters).filter(([, v]) => v.trim())))

const { items, cursor, state, reload, more } = usePagedList<DocumentSummary>(() => {
  const query = new URLSearchParams(active.value).toString()
  return `/nfce/documents${query && `?${query}`}`
})
onMounted(reload)

const statuses = [
  { value: '', label: 'Todas' },
  { value: 'identified', label: 'Só identificadas' },
  { value: 'retrieved', label: 'Completas, sem revisão' },
  { value: 'reviewed', label: 'Revisadas' },
]
const competences = computed(() => {
  const now = new Date()
  const months = Array.from({ length: 24 }, (_, i) => {
    const d = new Date(now.getFullYear(), now.getMonth() - i, 1)
    return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`
  })
  if (filters.competence && !months.includes(filters.competence)) months.push(filters.competence)
  return [{ value: '', label: 'Todos' }, ...months.map((m) => ({ value: m, label: formatCompetence(m) }))]
})

let timer: ReturnType<typeof setTimeout> | undefined
watch(filters, () => {
  clearTimeout(timer)
  timer = setTimeout(() => {
    void router.replace({ query: active.value }) // voltar da nota mantém os filtros
    void reload()
  }, 300)
})
onBeforeUnmount(() => clearTimeout(timer))
const clear = () => Object.assign(filters, { q: '', competence: '', status: '' })
</script>

<template>
  <div class="grid grid-cols-1 gap-5">
    <h1 class="text-2xl font-bold">Cupons</h1>
    <div class="grid grid-cols-2 gap-3 md:grid-cols-[minmax(0,1fr)_11rem_14rem]" role="search">
      <div class="col-span-2 md:col-span-1">
        <UiInput v-model="filters.q" label="Buscar" type="search" placeholder="Loja, item, CNPJ ou número" maxlength="200" autocomplete="off" />
      </div>
      <UiCombobox v-model="filters.competence" label="Mês" :options="competences" />
      <UiCombobox v-model="filters.status" label="Situação" :options="statuses" />
    </div>
    <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
    <UiAlert v-if="state.loaded && !items.length && !state.error">
      <template v-if="Object.keys(active).length">
        Nenhuma nota com estes filtros.
        <button type="button" class="font-medium text-brand underline" @click="clear">Limpar filtros</button>
      </template>
      <template v-else>
        Nenhuma nota neste workspace.
        <RouterLink :to="{ name: 'capture' }" class="font-medium text-brand underline">Capturar a primeira</RouterLink>
      </template>
    </UiAlert>
    <UiCard v-if="items.length" :aria-busy="state.busy">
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
    <UiButton v-if="cursor || (state.error && !state.loaded)" variant="secondary" class="justify-self-start" :busy="state.busy" @click="state.loaded ? more() : reload()">
      {{ state.loaded ? 'Carregar mais' : 'Tentar novamente' }}
    </UiButton>
  </div>
</template>
