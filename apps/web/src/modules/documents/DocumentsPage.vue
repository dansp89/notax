<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { UiAlert, UiButton, UiCombobox, UiInput } from '@notax/ui'
import LoadingShimmer from '../../components/LoadingShimmer.vue'
import IconButton from '../../components/IconButton.vue'
import ListGroup from '../../components/ListGroup.vue'
import SelectBar from '../../components/SelectBar.vue'
import type { DocumentSummary, FiscalPeriod } from '../../lib/api'
import { competenceTitle, countNotes, issuerLabel } from '../../lib/labels'
import { live, one } from '../../lib/live'
import { confirmBulk, useSelection } from '../../lib/selection'
import { workspace } from '../../lib/session'
import { useAction } from '../../lib/useAction'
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
const selection = useSelection(() => items.value.map((d) => d.id))
const bulk = useAction()
const removeMany = () =>
  bulk.run(async () => {
    const all = selection.all.value
    const done = await confirmBulk(
      '/nfce/documents/delete',
      all ? { filter: active.value } : { ids: selection.chosen.value },
      ({ count, skipped }) => ({
        title: `Apagar ${countNotes(count)}?`,
        text: `${all && Object.keys(active.value).length ? 'São todas as que atendem aos filtros. ' : all ? 'São todas as deste workspace. ' : ''}${skipped ? `${countNotes(skipped)} de mês fechado ${skipped === 1 ? 'fica' : 'ficam'}. ` : ''}Não dá para desfazer. Nada muda na SEFAZ.`,
        confirm: 'Apagar',
        danger: true,
        typed: all ? 'apagar' : undefined,
      }),
      'Nada para apagar: as notas são de mês fechado ou já saíram.',
    )
    if (done) selection.stop()
    void loadMonths()
    await reload()
  })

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
  selection.reset()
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
    <UiAlert v-if="state.error || bulk.state.error" tone="error">{{ state.error || bulk.state.error }}</UiAlert>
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
    <SelectBar v-if="canDelete && items.length" v-slot="{ empty }" :selection="selection" :all-label="Object.keys(active).length ? 'Todas com estes filtros' : 'Todas as notas'" :summary="cursor ? `Mais de ${countNotes(items.length)}` : countNotes(items.length)" class="-my-2">
      <IconButton icon="trash" label="Apagar as selecionadas" tone="danger" :disabled="empty || bulk.state.busy" @click="removeMany" />
    </SelectBar>
    <ListGroup v-if="items.length" tag="ul" :aria-busy="state.busy">
      <li v-for="d in items" :key="d.id" class="flex items-center">
        <label v-if="selection.on.value" class="flex min-w-0 flex-1 cursor-pointer items-center pl-4">
          <input type="checkbox" class="size-5 shrink-0 accent-brand" :aria-label="`${issuerLabel(d)}, nº ${d.number}`" :checked="selection.has(d.id)" @change="selection.toggle(d.id)" />
          <DocumentRow :document="d" inert class="min-w-0 flex-1" />
        </label>
        <DocumentRow v-else :document="d" class="min-w-0 flex-1" />
        <IconButton v-if="canDelete && !selection.on.value" icon="trash" :label="`Apagar ${issuerLabel(d)}, nº ${d.number}`" tone="danger" class="mr-2" @click="remove(d)" />
      </li>
    </ListGroup>
    <UiButton v-if="cursor || (state.error && !state.loaded)" variant="secondary" class="justify-self-start" :busy="state.busy" @click="state.loaded ? more() : reload()">
      {{ state.loaded ? 'Carregar mais' : 'Tentar novamente' }}
    </UiButton>
  </div>
</template>
