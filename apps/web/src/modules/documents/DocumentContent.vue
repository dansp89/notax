<script setup lang="ts">
import { computed, ref } from 'vue'
import { UiCard } from '@notax/ui'
import IconButton from '../../components/IconButton.vue'
import type { DocumentDetail } from '../../lib/api'
import { authorizationLabel, formatAccessKey, competenceTitle, formatDate, formatDateTime, formatDecimal, formatMoney, formatTaxId, paymentLabel, taxLabel } from '../../lib/labels'
import SefazLink from './SefazLink.vue'

/** Sem `section`, mostra tudo em sequência. */
const props = defineProps<{ document: DocumentDetail; section?: 'items' | 'data' }>()

const facts = computed(() => {
  const d = props.document
  const issuer = d.parties.find((p) => p.role === 'issuer')
  const rows: [string, string | null | undefined][] = [
    ['CNPJ/CPF do emitente', d.issuerTaxId && formatTaxId(d.issuerTaxId)],
    ['Razão social', ['xml', 'sefaz'].includes(d.dataSource) ? issuer?.name : null],
    ['Cidade', issuer?.city && [issuer.city, issuer.uf].filter(Boolean).join(' - ')],
    ['Número e série', `${d.number} / ${d.series}`],
    ['Emissão', d.issueDate && formatDate(d.issueDate)],
    ['Competência', competenceTitle(d.competence)],
    ['Descontos', d.discountAmount && formatMoney(d.discountAmount)],
    ['Tributos aproximados', d.approxTaxesAmount && formatMoney(d.approxTaxesAmount)],
    ['Situação', d.fiscalStatus === 'authorized' ? authorizationLabel(d) : d.fiscalStatus === 'cancelled' ? 'Cancelada pelo emitente, segundo a SEFAZ.' : null],
    ['Protocolo de autorização', d.authorizationProtocol],
    ['Capturada em', formatDateTime(d.createdAt)],
  ]
  return rows.filter((r): r is [string, string] => !!r[1])
})

const copied = ref<boolean>()
let timer: ReturnType<typeof setTimeout> | undefined

/** Copia sem espaços, como o site da SEFAZ e os sistemas contábeis esperam. */
function copyKey() {
  clearTimeout(timer)
  navigator.clipboard.writeText(props.document.accessKey!).then(
    () => (copied.value = true),
    () => (copied.value = false),
  )
  timer = setTimeout(() => (copied.value = undefined), 3000)
}
</script>

<template>
  <UiCard v-if="section !== 'data' && document.items.length" :title="`Itens (${document.items.length})`">
    <ul class="divide-y divide-line">
      <li v-for="i in document.items" :key="i.id" class="py-3">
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
    <p v-if="document.dataSource === 'xml'" class="mt-3 border-t border-line pt-3 text-sm text-muted">Os tributos são os declarados na nota e não representam créditos.</p>
  </UiCard>

  <UiCard v-if="section !== 'items' && document.payments.length" title="Pagamento">
    <ul class="grid gap-2">
      <li v-for="p in document.payments" :key="p.position" class="flex justify-between gap-4">
        <span>{{ paymentLabel(p.methodCode) }}</span><span class="tabular-nums">{{ formatMoney(p.amount) }}</span>
      </li>
      <li v-if="document.changeAmount" class="flex justify-between gap-4 text-muted">
        <span>Troco</span><span class="tabular-nums">{{ formatMoney(document.changeAmount) }}</span>
      </li>
    </ul>
  </UiCard>

  <UiCard v-if="section !== 'items'" title="Dados da nota">
    <dl class="grid gap-x-6 gap-y-3 sm:grid-cols-[13rem_minmax(0,1fr)]">
      <template v-for="[label, value] in facts" :key="label">
        <dt class="text-sm text-muted sm:py-0.5">{{ label }}</dt>
        <dd class="-mt-2 break-words sm:mt-0">{{ value }}</dd>
      </template>
      <template v-if="document.accessKey">
        <dt class="text-sm text-muted sm:py-0.5">Chave de acesso</dt>
        <dd class="-mt-2 sm:mt-0">
          <span class="flex items-center gap-1">
            <button
              type="button"
              title="Copiar chave de acesso"
              class="min-w-0 cursor-pointer rounded-md text-left break-words select-text hover:text-brand focus-visible:outline-2 focus-visible:outline-brand"
              @click="copyKey"
            >
              {{ formatAccessKey(document.accessKey) }}
            </button>
            <IconButton class="-my-2.5" :tone="copied ? 'brand' : undefined" :icon="copied ? 'check' : 'copy'" label="Copiar chave de acesso" @click="copyKey" />
          </span>
          <p role="status" class="text-sm">
            <span v-if="copied" class="my-1 inline-block rounded-md bg-success-strong px-2 py-0.5 font-medium text-white">Chave copiada</span>
            <span v-else-if="copied === false" class="text-danger">Não foi possível copiar. Selecione a chave acima.</span>
          </p>
          <SefazLink v-if="document.pageUrl || document.dataSource === 'xml'" :document="document" />
        </dd>
      </template>
    </dl>
  </UiCard>
</template>
