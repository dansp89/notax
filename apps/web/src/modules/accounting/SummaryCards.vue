<script setup lang="ts">
import { computed } from 'vue'
import { UiCard } from '@notax/ui'
import type { FiscalPeriodSummary } from '../../lib/api'
import { countNotes, formatMoney, formatTaxId, pendingLabel, taxLabel } from '../../lib/labels'

const props = defineProps<{ summary: FiscalPeriodSummary; section?: 'totals' | 'issuers' }>()
const totals = computed(() => {
  const r = props.summary
  const rows: [string, string | number][] = [
    ['Notas', r.documentCount],
    ['Com os dados completos', r.completeCount],
    ['Revisadas', r.reviewedCount],
    ['Itens', r.itemCount],
  ]
  if (r.withoutTotalCount) rows.push(['Sem valor, fora do total', r.withoutTotalCount])
  return rows
})
</script>

<template>
  <UiCard v-if="section !== 'issuers'" title="Notas do mês">
    <dl class="grid gap-2">
      <div v-for="[label, value] in totals" :key="label" class="flex justify-between gap-4">
        <dt class="text-muted">{{ label }}</dt>
        <dd class="font-medium tabular-nums">{{ value }}</dd>
      </div>
    </dl>
    <slot />
  </UiCard>

  <UiCard v-if="section !== 'issuers' && summary.pending.length" :title="`Pendências em ${countNotes(summary.pendingDocumentCount)}`">
    <ul class="grid gap-2">
      <li v-for="p in summary.pending" :key="p.code" class="flex justify-between gap-4">
        <span>{{ pendingLabel(p.code) }}</span><span class="font-medium tabular-nums">{{ p.documentCount }}</span>
      </li>
    </ul>
    <p class="mt-3 text-sm text-muted">Uma nota pode ter mais de uma pendência. O pacote traz a lista completa.</p>
  </UiCard>

  <UiCard v-if="section !== 'totals' && summary.issuers.length" title="Por emitente">
    <ul class="-my-2 divide-y divide-line">
      <li v-for="(i, n) in summary.issuers" :key="n" class="flex justify-between gap-4 py-3">
        <div class="min-w-0">
          <p class="font-medium break-words">{{ i.name ?? 'Emitente não informado' }}</p>
          <p class="text-sm text-muted">{{ i.taxId ? `${formatTaxId(i.taxId)} · ` : '' }}{{ countNotes(i.documentCount) }}</p>
        </div>
        <p class="shrink-0 font-medium tabular-nums">{{ formatMoney(i.totalAmount) }}</p>
      </li>
    </ul>
  </UiCard>

  <UiCard v-if="section !== 'issuers' && summary.taxes.length" title="Tributos declarados">
    <dl class="grid gap-2">
      <div v-for="t in summary.taxes" :key="t.tax" class="flex justify-between gap-4">
        <dt>{{ taxLabel(t.tax) }}</dt>
        <dd class="font-medium tabular-nums">{{ formatMoney(t.amount) }}</dd>
      </div>
    </dl>
    <p class="mt-3 border-t border-line pt-3 text-sm text-muted">Somas do que as notas declaram. Não são créditos: qualquer aproveitamento depende de análise contábil.</p>
  </UiCard>
</template>
