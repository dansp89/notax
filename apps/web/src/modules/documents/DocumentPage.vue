<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { UiAlert, UiButton } from '@notax/ui'
import TabBar from '../../components/TabBar.vue'
import { api, type DocumentDetail } from '../../lib/api'
import { authorizationLabel, fieldLabels, formatDateTime, formatMoney, issuerLabel } from '../../lib/labels'
import { followLookup } from '../../lib/lookup'
import { workspace } from '../../lib/session'
import { useAction } from '../../lib/useAction'
import DocumentContent from './DocumentContent.vue'
import FilesCard from './FilesCard.vue'
import HistoryCard from './HistoryCard.vue'
import ReviewCard from './ReviewCard.vue'
import SefazLink from './SefazLink.vue'
import StatusText from './StatusText.vue'

const props = defineProps<{ id: string }>()
const doc = ref<DocumentDetail>()
const canEdit = computed(() => workspace.value && workspace.value.role !== 'viewer')
type Tab = 'itens' | 'dados' | 'revisao' | 'arquivos' | 'historico'
const tabs = computed(() => {
  const d = doc.value
  const all: { id: Tab; label: string; show: boolean }[] = [
    { id: 'itens', label: `Itens (${d?.items.length})`, show: !!d?.items.length },
    { id: 'dados', label: 'Dados', show: true },
    { id: 'revisao', label: 'Revisão', show: true },
    { id: 'arquivos', label: 'Arquivos', show: d?.dataSource === 'xml' },
    { id: 'historico', label: 'Histórico', show: true },
  ]
  return all.filter((t) => t.show)
})
/** Enquanto ninguém escolhe, vale a primeira: os itens assumem quando chegam da SEFAZ. */
const chosen = ref<Tab>()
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
    doc.value = await api<DocumentDetail>('GET', path)
    follow()
  }),
)
const retry = () =>
  run(async () => {
    updated(await api<DocumentDetail>('POST', `${path}/retry`))
    follow()
  })

const router = useRouter()
function remove() {
  if (!confirm('Apagar esta nota do NotaX? Os dados e o XML dela serão apagados, e não dá para desfazer. Nada muda na SEFAZ.')) return
  return run(async () => {
    await api('DELETE', path)
    gone.abort()
    await router.replace({ name: 'documents' })
  })
}

const lookupErrors: Record<string, string> = {
  UNAVAILABLE: 'O site da SEFAZ não respondeu.',
  UNEXPECTED_PAGE: 'A SEFAZ não mostrou esta nota. Ela pode ainda não estar disponível.',
  MISMATCH: 'A SEFAZ mostrou dados que não correspondem a esta chave, e eles não foram gravados.',
  DISABLED: 'A consulta à SEFAZ foi desligada.',
}
</script>

<template>
  <div class="grid grid-cols-1 gap-5">
    <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
    <template v-if="doc">
      <header class="grid grid-cols-1 gap-2">
        <h1 class="text-2xl font-bold break-words">{{ issuerLabel(doc) }}</h1>
        <p class="flex items-center gap-3">
          <span class="text-xl font-semibold tabular-nums">{{ doc.totalAmount ? formatMoney(doc.totalAmount) : 'Valor não informado' }}</span>
          <StatusText :document="doc" />
        </p>
        <p v-if="doc.manualFields.length" class="text-sm text-muted">Informado manualmente: {{ doc.manualFields.map((f) => fieldLabels[f]).join(', ') }}.</p>
        <p v-if="doc.reviewedAt" class="text-sm text-muted">Revisada por {{ doc.reviewedByName }} em {{ formatDateTime(doc.reviewedAt) }}.</p>
      </header>

      <UiAlert v-if="doc.fiscalStatus === 'cancelled'" tone="error">Esta nota foi cancelada pelo emitente, segundo a SEFAZ. Ela não entra nos totais da contabilidade.</UiAlert>
      <UiAlert v-if="doc.dataSource === 'sefaz'" tone="success">
        <p>Dados lidos da página da SEFAZ. Ela não informa os tributos de cada item nem substitui o XML.</p>
        <p class="mt-2"><RouterLink :to="{ name: 'capture' }" class="py-1 font-medium text-brand underline">Importar XML</RouterLink></p>
      </UiAlert>
      <UiAlert v-else-if="doc.lookup?.status === 'pending'"><p role="status">Buscando os dados desta nota na SEFAZ…</p></UiAlert>
      <UiAlert v-else-if="doc.dataSource !== 'xml'">
        <p v-if="doc.lookup?.error">{{ lookupErrors[doc.lookup.error] }}</p>
        <p v-else>
          Esta nota foi identificada, mas {{ doc.dataSource === 'qr_code' ? 'o QR Code' : 'a chave de acesso' }} não informa os itens. Leia o QR Code do cupom ou importe o XML para completá-la.
        </p>
        <UiButton v-if="doc.lookup && canEdit" variant="secondary" class="mt-3" :busy="state.busy" @click="retry">Buscar de novo na SEFAZ</UiButton>
        <p class="mt-2"><RouterLink :to="{ name: 'capture' }" class="py-1 font-medium text-brand underline">Capturar de outra forma</RouterLink></p>
        <SefazLink :document="doc" class="mt-1" />
      </UiAlert>
      <UiAlert v-else-if="doc.fiscalStatus === 'unknown'">O XML não traz um protocolo de autorização. A situação fiscal desta nota não está comprovada.</UiAlert>
      <UiAlert v-else-if="doc.fiscalStatus === 'authorized'" tone="success">{{ authorizationLabel(doc) }}</UiAlert>
      <UiAlert v-if="doc.warnings.includes('SEFAZ_NOTICE')" tone="error">
        <p>A página da SEFAZ traz um aviso sobre esta nota, que pode ter sido cancelada. Confira antes de usá-la.</p>
        <SefazLink :document="doc" class="mt-1" />
      </UiAlert>
      <UiAlert v-if="doc.warnings.includes('ITEMS_TOTAL_MISMATCH')" tone="error">A soma dos itens é diferente do total declarado na nota.</UiAlert>

      <TabBar v-model="tab" :tabs="tabs" label="Detalhes da nota" />
      <!-- Os painéis continuam montados: trocar de aba não perde o que foi digitado. -->
      <div v-for="t in tabs" v-show="tab === t.id" :id="`painel-${t.id}`" :key="t.id" role="tabpanel" :aria-labelledby="`aba-${t.id}`" class="grid grid-cols-1 gap-5">
        <DocumentContent v-if="t.id === 'itens'" :document="doc" section="items" />
        <DocumentContent v-else-if="t.id === 'dados'" :document="doc" section="data" />
        <ReviewCard v-else-if="t.id === 'revisao'" :document="doc" @updated="updated" />
        <FilesCard v-else-if="t.id === 'arquivos'" :document-id="doc.id" @downloaded="activity++" />
        <HistoryCard v-else :key="activity" :document-id="doc.id" />
      </div>
      <UiButton v-if="canEdit" variant="danger" class="justify-self-start" :busy="state.busy" @click="remove">Apagar nota</UiButton>
    </template>
  </div>
</template>
