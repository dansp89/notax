<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { UiAlert } from '@notax/ui'
import { api, type DocumentDetail } from '../../lib/api'
import { fieldLabels, formatDateTime, formatMoney, issuerLabel } from '../../lib/labels'
import { useAction } from '../../lib/useAction'
import DocumentContent from './DocumentContent.vue'
import FilesCard from './FilesCard.vue'
import HistoryCard from './HistoryCard.vue'
import ReviewCard from './ReviewCard.vue'
import StatusText from './StatusText.vue'

const props = defineProps<{ id: string }>()
const doc = ref<DocumentDetail>()
const activity = ref(0) // muda quando há algo novo no histórico
const { state, run } = useAction()

function updated(next: DocumentDetail) {
  doc.value = next
  activity.value++
}
onMounted(() =>
  run(async () => {
    doc.value = await api<DocumentDetail>('GET', `/nfce/documents/${encodeURIComponent(props.id)}`)
  }),
)
</script>

<template>
  <div class="grid grid-cols-1 gap-5">
    <RouterLink :to="{ name: 'documents' }" class="justify-self-start py-1 text-sm font-medium text-brand underline-offset-4 hover:underline">Voltar para cupons</RouterLink>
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

      <UiAlert v-if="doc.dataSource !== 'xml'">
        <p>
          Esta nota foi identificada, mas {{ doc.dataSource === 'qr_code' ? 'o QR Code' : 'a chave de acesso' }} não informa os itens. Importe o XML para completá-la.
        </p>
        <p class="mt-2 flex flex-wrap gap-x-5">
          <RouterLink :to="{ name: 'capture' }" class="py-1 font-medium text-brand underline">Importar XML</RouterLink>
          <a v-if="doc.lookupUrl" :href="doc.lookupUrl" target="_blank" rel="noopener noreferrer" class="py-1 font-medium text-brand underline">Conferir no site da SEFAZ</a>
        </p>
      </UiAlert>
      <UiAlert v-else-if="doc.fiscalStatus === 'unknown'">O XML não traz um protocolo de autorização. A situação fiscal desta nota não está comprovada.</UiAlert>
      <UiAlert v-else-if="doc.fiscalStatus === 'authorized'" tone="success">Autorizada, segundo o protocolo contido no XML. A assinatura digital não foi verificada.</UiAlert>
      <UiAlert v-if="doc.warnings.includes('ITEMS_TOTAL_MISMATCH')" tone="error">A soma dos itens é diferente do total de produtos declarado na nota.</UiAlert>

      <DocumentContent :document="doc" />
      <ReviewCard :document="doc" @updated="updated" />
      <FilesCard v-if="doc.dataSource === 'xml'" :document-id="doc.id" @downloaded="activity++" />
      <HistoryCard :key="activity" :document-id="doc.id" />
    </template>
  </div>
</template>
