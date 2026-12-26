<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { UiAlert, UiCard } from '@notax/ui'
import { api, type DocumentDetail } from '../../lib/api'
import { formatAccessKey, formatCompetence, formatDate, formatDateTime, formatDecimal, formatMoney, formatTaxId, fieldLabels, issuerLabel, paymentLabel, taxLabel } from '../../lib/labels'
import { useAction } from '../../lib/useAction'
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

const facts = computed(() => {
  const d = doc.value
  if (!d) return []
  const issuer = d.parties.find((p) => p.role === 'issuer')
  const rows: [string, string | null | undefined][] = [
    ['CNPJ/CPF do emitente', d.issuerTaxId && formatTaxId(d.issuerTaxId)],
    ['Razão social', d.dataSource === 'xml' ? issuer?.name : null],
    ['Cidade', issuer?.city && [issuer.city, issuer.uf].filter(Boolean).join(' - ')],
    ['Número e série', `${d.number} / ${d.series}`],
    ['Emissão', d.issueDate && formatDate(d.issueDate)],
    ['Competência', formatCompetence(d.competence)],
    ['Descontos', d.discountAmount && formatMoney(d.discountAmount)],
    ['Tributos aproximados', d.approxTaxesAmount && formatMoney(d.approxTaxesAmount)],
    ['Protocolo de autorização', d.authorizationProtocol],
    ['Chave de acesso', d.accessKey && formatAccessKey(d.accessKey)],
    ['Capturada em', formatDateTime(d.createdAt)],
  ]
  return rows.filter((r): r is [string, string] => !!r[1])
})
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

      <UiCard v-if="doc.items.length" :title="`Itens (${doc.items.length})`">
        <ul class="divide-y divide-line">
          <li v-for="i in doc.items" :key="i.id" class="py-3">
            <div class="flex justify-between gap-4">
              <div class="min-w-0">
                <p class="font-medium break-words">{{ i.description }}</p>
                <p class="text-sm text-muted">{{ formatDecimal(i.quantity) }} {{ i.unit }} × R$ {{ formatDecimal(i.unitPrice, 2) }}</p>
              </div>
              <div class="shrink-0 text-right tabular-nums">
                <p class="font-medium">{{ formatMoney(i.grossAmount) }}</p>
                <p v-if="i.discountAmount" class="text-sm text-muted">Desconto {{ formatMoney(i.discountAmount) }}</p>
              </div>
            </div>
            <details v-if="i.taxes.length" class="mt-1 text-sm">
              <summary class="cursor-pointer py-1 text-brand">Tributos declarados</summary>
              <ul class="mt-1 grid gap-1 text-muted">
                <li v-for="(t, n) in i.taxes" :key="n" class="flex justify-between gap-4">
                  <span>{{ taxLabel(t.tax) }}<template v-if="t.situationCode"> · código {{ t.situationCode }}</template><template v-if="t.rate"> · {{ formatDecimal(t.rate) }}%</template></span>
                  <span class="tabular-nums">{{ t.amount ? formatMoney(t.amount) : 'Sem valor' }}</span>
                </li>
              </ul>
            </details>
          </li>
        </ul>
        <p class="mt-3 border-t border-line pt-3 text-sm text-muted">Os tributos são os declarados na nota e não representam créditos.</p>
      </UiCard>

      <UiCard v-if="doc.payments.length" title="Pagamento">
        <ul class="grid gap-2">
          <li v-for="p in doc.payments" :key="p.position" class="flex justify-between gap-4">
            <span>{{ paymentLabel(p.methodCode) }}</span><span class="tabular-nums">{{ formatMoney(p.amount) }}</span>
          </li>
          <li v-if="doc.changeAmount" class="flex justify-between gap-4 text-muted">
            <span>Troco</span><span class="tabular-nums">{{ formatMoney(doc.changeAmount) }}</span>
          </li>
        </ul>
      </UiCard>

      <UiCard title="Dados da nota">
        <dl class="grid gap-x-6 gap-y-3 sm:grid-cols-[13rem_minmax(0,1fr)]">
          <template v-for="[label, value] in facts" :key="label">
            <dt class="text-sm text-muted sm:py-0.5">{{ label }}</dt>
            <dd class="-mt-2 break-words sm:mt-0">{{ value }}</dd>
          </template>
        </dl>
      </UiCard>

      <ReviewCard :document="doc" @updated="updated" />
      <FilesCard v-if="doc.dataSource === 'xml'" :document-id="doc.id" @downloaded="activity++" />
      <HistoryCard :key="activity" :document-id="doc.id" />
    </template>
  </div>
</template>
