<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { UiAlert, UiButton, UiCombobox, UiInput } from '@notax/ui'
import LoadingShimmer from '../../components/LoadingShimmer.vue'
import IconButton from '../../components/IconButton.vue'
import ListGroup from '../../components/ListGroup.vue'
import type { DocumentSummary, FiscalPeriod } from '../../lib/api'
import { competenceTitle, issuerLabel } from '../../lib/labels'
import { live, one } from '../../lib/live'
import { workspace } from '../../lib/session'
import { usePagedList } from '../../lib/usePagedList'
import { prefetchDocuments } from '../../lib/warm'
import DocumentRow from './DocumentRow.vue'
import { removeDocument } from './removeDocument'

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
watch(items, prefetchDocuments)

const canDelete = computed(() => workspace.value && workspace.value.role !== 'viewer')
async function remove(d: DocumentSummary) {
  if (!(await removeDocument(d))) return
  items.value = items.value.filter((x) => x.id !== d.id)
  void loadMonths()
  if (!items.value.length) await reload()
}

const statuses = [
  { value: '', label: 'Todas' },
  { value: 'identified', label: 'Só identificadas' },
  { value: 'retrieved', label: 'Completas, sem revisão' },
  { value: 'reviewed', label: 'Revisadas' },
]
/** Só os meses que têm notas. Sem a lista, os outros filtros continuam funcionando. */
const months = ref<string[]>([])
async function loadMonths() {
  const show = (list: { items: FiscalPeriod[] }) => void (months.value = list.items.filter((p) => p.documentCount).map((p) => p.competence))
  await live(one<{ items: FiscalPeriod[] }>('/fiscal-periods?limit=100'), show).catch(() => {})
}
onMounted(loadMonths)
const competences = computed(() => {
  const all = !filters.competence || months.value.includes(filters.competence) ? months.value : [...months.value, filters.competence]
  return [{ value: '', label: 'Todos' }, ...all.map((m) => ({ value: m, label: competenceTitle(m) }))]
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
    <div class="grid grid-cols-2 gap-3 md:grid-cols-[minmax(0,1fr)_11rem_14rem]" role="search">
      <div class="col-span-2 md:col-span-1">
        <UiInput v-model="filters.q" label="Buscar" type="search" placeholder="Loja, item, CNPJ ou número" maxlength="200" autocomplete="off" />
      </div>
      <UiCombobox v-model="filters.competence" label="Mês" :options="competences" />
      <UiCombobox v-model="filters.status" label="Situação" :options="statuses" />
    </div>
    <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
    <LoadingShimmer v-if="!state.loaded && !state.error" kind="rows" :count="8" />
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
    <ListGroup v-if="items.length" tag="ul" :aria-busy="state.busy">
      <li v-for="d in items" :key="d.id" class="flex items-center">
        <DocumentRow :document="d" class="min-w-0 flex-1" />
        <IconButton v-if="canDelete" icon="trash" :label="`Apagar ${issuerLabel(d)}, nº ${d.number}`" tone="danger" class="mr-2" @click="remove(d)" />
      </li>
    </ListGroup>
    <UiButton v-if="cursor || (state.error && !state.loaded)" variant="secondary" class="justify-self-start" :busy="state.busy" @click="state.loaded ? more() : reload()">
      {{ state.loaded ? 'Carregar mais' : 'Tentar novamente' }}
    </UiButton>
  </div>
</template>
