<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, useTemplateRef } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { UiAlert, UiButton } from '@notax/ui'
import LoadingShimmer from '../../components/LoadingShimmer.vue'
import TabBar from '../../components/TabBar.vue'
import { api, type DocumentDetail } from '../../lib/api'
import { fieldLabels, formatDateTime, formatMoney, issuerLabel } from '../../lib/labels'
import { live, one } from '../../lib/live'
import { followLookup } from '../../lib/lookup'
import { discardAll } from '../../lib/saving'
import { workspace } from '../../lib/session'
import { useAction } from '../../lib/useAction'
import DetailsDialog from './DetailsDialog.vue'
import DocumentContent from './DocumentContent.vue'
import HistoryCard from './HistoryCard.vue'
import PdfCard from './PdfCard.vue'
import { removeDocument } from './removeDocument'
import ReviewCard from './ReviewCard.vue'
import SefazConsult from './SefazConsult.vue'
import StatusText from './StatusText.vue'

const props = defineProps<{ id: string }>()
const doc = ref<DocumentDetail>()
const canEdit = computed(() => workspace.value && workspace.value.role !== 'viewer')
type Tab = 'itens' | 'pdf' | 'dados' | 'revisao' | 'historico'
/** Tem os itens e os valores, e não só a identificação. */
const complete = computed(() => ['xml', 'sefaz'].includes(doc.value?.dataSource ?? ''))
const tabs = computed(() => {
  const d = doc.value
  const all: { id: Tab; label: string; show: boolean }[] = [
    { id: 'itens', label: `Itens (${d?.items.length})`, show: !!d?.items.length },
    { id: 'pdf', label: 'PDF', show: true },
    { id: 'dados', label: 'Dados', show: true },
    { id: 'revisao', label: 'Revisão', show: true },
    { id: 'historico', label: 'Histórico', show: true },
  ]
  return all.filter((t) => t.show)
})
/** Enquanto ninguém escolhe, vale a primeira: os itens assumem quando chegam da SEFAZ. */
const details = useTemplateRef('details')
const chosen = ref<Tab | undefined>(useRoute().query.aba === 'pdf' ? 'pdf' : undefined)
const pdfOpened = computed<boolean>((before) => before || tab.value === 'pdf') // só é gerado quando alguém abre
const tab = computed({
  get: () => tabs.value.find((t) => t.id === chosen.value)?.id ?? tabs.value[0]!.id,
  set: (id) => (chosen.value = id),
})
const activity = ref(0) // muda quando há algo novo no histórico
const { state, run } = useAction()

function updated(next: DocumentDetail) {
  doc.value = next
  activity.value++
}
const path = `/nfce/documents/${encodeURIComponent(props.id)}`
const gone = new AbortController()
onBeforeUnmount(() => gone.abort())

function follow() {
  if (doc.value?.lookup?.status === 'pending') void followLookup(props.id, (d) => d.version !== doc.value?.version || d.lookup?.status !== 'pending' ? updated(d) : undefined, gone.signal)
}
onMounted(() =>
  run(async () => {
    await live(one<DocumentDetail>(path), (d) => {
      const first = !doc.value
      if (first) doc.value = d
      else if (d.version !== doc.value?.version || d.lookup?.status !== doc.value.lookup?.status) updated(d)
      if (first) follow()
    })
  }),
)
const retry = () =>
  run(async () => {
    updated(await api<DocumentDetail>('POST', `${path}/retry`))
    follow()
  })

const consulting = ref(false)
async function consulted() {
  consulting.value = false
  await run(async () => updated(await api<DocumentDetail>('GET', path)))
}

const router = useRouter()
async function remove() {
  if (!doc.value || !(await removeDocument(doc.value))) return
  gone.abort()
  discardAll()
  await router.replace({ name: 'documents' })
}

const lookupErrors: Record<string, string> = {
  UNAVAILABLE: 'O site da SEFAZ não respondeu.',
  UNEXPECTED_PAGE: 'A SEFAZ não mostrou esta nota. Ela pode ainda não estar disponível.',
  MISMATCH: 'A SEFAZ mostrou dados que não correspondem a esta chave, e eles não foram gravados.',
  DISABLED: 'A consulta à SEFAZ foi desligada.',
}
</script>

<template>
  <div class="grid grid-cols-1 gap-4">
    <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
    <LoadingShimmer v-if="!doc && !state.error" kind="detail" :count="6" />
    <template v-if="doc">
      <Teleport defer to="#page-heading">
        <div class="relative flex flex-col rounded-xl transition hover:opacity-80 active:scale-[.99] md:flex-row md:items-center md:justify-between md:gap-6">
          <!-- A área do botão cobre o título inteiro, com o valor e a etiqueta. -->
          <h1 class="flex min-w-0 text-lg leading-tight font-bold tracking-tight md:text-2xl">
            <button type="button" aria-haspopup="dialog" title="Ver os detalhes da nota" class="min-w-0 cursor-pointer truncate text-left after:absolute after:inset-0 after:rounded-xl focus-visible:outline-none focus-visible:after:outline-2 focus-visible:after:outline-brand" @click="details?.show()">{{ issuerLabel(doc) }}</button>
          </h1>
          <p class="flex shrink-0 items-center gap-2 md:gap-3">
            <span class="text-sm font-semibold whitespace-nowrap tabular-nums md:text-xl">{{ doc.totalAmount ? formatMoney(doc.totalAmount) : 'Valor não informado' }}</span>
            <StatusText :document="doc" />
          </p>
        </div>
      </Teleport>
      <DetailsDialog ref="details" :document="doc" />
      <div v-if="doc.manualFields.length || doc.reviewedAt" class="grid gap-1 px-1 text-sm text-muted">
        <p v-if="doc.manualFields.length">Informado manualmente: {{ doc.manualFields.map((f) => fieldLabels[f]).join(', ') }}.</p>
        <p v-if="doc.reviewedAt">Revisada por {{ doc.reviewedByName }} em {{ formatDateTime(doc.reviewedAt) }}.</p>
      </div>

      <UiAlert v-if="doc.fiscalStatus === 'cancelled'" tone="error">Esta nota foi cancelada pelo emitente, segundo a SEFAZ. Ela não entra nos totais da contabilidade.</UiAlert>
      <UiAlert v-if="doc.lookup?.status === 'pending' && !complete"><p role="status">Buscando os dados desta nota na SEFAZ…</p><LoadingShimmer kind="lines" :count="2" class="mt-3" label="Buscando na SEFAZ" /></UiAlert>
      <UiAlert v-else-if="!complete" tone="warning">
        <p v-if="doc.lookup?.error">{{ lookupErrors[doc.lookup.error] }}</p>
        <p v-else>
          Esta nota foi identificada, mas {{ doc.dataSource === 'qr_code' ? 'o QR Code' : 'a chave de acesso' }} não informa os itens. Leia o QR Code do cupom ou consulte a chave na SEFAZ para completá-la.
        </p>
        <UiButton v-if="doc.lookup && canEdit" variant="secondary" class="mt-3" :busy="state.busy" @click="retry">Buscar de novo na SEFAZ</UiButton>
        <p class="mt-2"><RouterLink :to="{ name: 'capture' }" class="py-1 font-medium text-brand underline">Capturar de outra forma</RouterLink></p>
        <template v-if="canEdit && doc.accessKey">
          <SefazConsult v-if="consulting" class="mt-3" :access-key="doc.accessKey" @saved="consulted" @close="consulting = false" />
          <UiButton v-else :variant="doc.lookup ? 'secondary' : 'primary'" class="mt-3" @click="consulting = true">Trazer os itens da SEFAZ</UiButton>
        </template>
      </UiAlert>
      <UiAlert v-else-if="doc.dataSource === 'xml' && doc.fiscalStatus === 'unknown'" tone="warning">Esta nota não traz um protocolo de autorização. A situação fiscal dela não está comprovada.</UiAlert>
      <UiAlert v-if="doc.warnings.includes('SEFAZ_NOTICE')" tone="warning">
        <p>A página da SEFAZ traz um aviso sobre esta nota, que pode ter sido cancelada. Confira antes de usá-la.</p>
      </UiAlert>
      <UiAlert v-if="doc.warnings.includes('ITEMS_TOTAL_MISMATCH')" tone="error">A soma dos itens é diferente do total declarado na nota.</UiAlert>

      <TabBar v-model="tab" :tabs="tabs" label="Detalhes da nota" />
      <!-- Os painéis continuam montados: trocar de aba não perde o que foi digitado. -->
      <div v-for="t in tabs" v-show="tab === t.id" :id="`painel-${t.id}`" :key="t.id" role="tabpanel" :aria-labelledby="`aba-${t.id}`" class="grid grid-cols-1 gap-5">
        <DocumentContent v-if="t.id === 'itens'" :document="doc" section="items" />
        <template v-else-if="t.id === 'pdf'"><PdfCard v-if="pdfOpened" :document="doc" /></template>
        <DocumentContent v-else-if="t.id === 'dados'" :document="doc" section="data" />
        <ReviewCard v-else-if="t.id === 'revisao'" :document="doc" @updated="updated" />
        <HistoryCard v-else :key="activity" :document-id="doc.id" />
      </div>
      <UiButton v-if="canEdit" variant="danger" class="justify-self-start" :busy="state.busy" @click="remove">Apagar nota</UiButton>
    </template>
  </div>
</template>
