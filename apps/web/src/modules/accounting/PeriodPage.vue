<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { UiAlert, UiButton, UiCard } from '@notax/ui'
import { api, ApiError, type FiscalPeriod, type FiscalPeriodReview } from '../../lib/api'
import { countNotes, formatCompetence, formatDateTime, formatMoney, formatTaxId, pendingLabel, taxLabel } from '../../lib/labels'
import { workspace } from '../../lib/session'
import { useAction } from '../../lib/useAction'
import PackagesCard from './PackagesCard.vue'

const props = defineProps<{ id: string }>()
const base = `/fiscal-periods/${encodeURIComponent(props.id)}`
const period = ref<FiscalPeriod>()
const review = ref<FiscalPeriodReview>()
const acknowledged = ref(false)
const { state, run } = useAction()

const canClose = computed(() => workspace.value?.role === 'owner' || workspace.value?.role === 'admin')
const documents = computed(() => ({ name: 'documents', query: { competence: period.value?.competence } }))
const totals = computed(() => {
  const r = review.value
  if (!r) return []
  const rows: [string, string | number][] = [
    ['Notas', r.documentCount],
    ['Com XML', r.completeCount],
    ['Revisadas', r.reviewedCount],
    ['Itens', r.itemCount],
  ]
  if (r.withoutTotalCount) rows.push(['Sem valor, fora do total', r.withoutTotalCount])
  return rows
})

async function load() {
  // A conferência vem primeiro: se algo mudar depois dela, o fechamento é recusado.
  review.value = await api<FiscalPeriodReview>('GET', `${base}/summary`)
  period.value = await api<FiscalPeriod>('GET', base)
  acknowledged.value = false
}
onMounted(() => run(load))

/** Se outra pessoa mudou o mês, mostra a situação nova junto com o aviso. */
const change = (path: string, body?: unknown) =>
  run(async () => {
    try {
      await api<FiscalPeriod>('POST', base + path, body)
    } catch (e) {
      if (e instanceof ApiError && e.status === 409) await load()
      throw e
    }
    await load()
  })
const close = () => change('/close', { revision: review.value?.revision, acknowledgePending: acknowledged.value })
const reopen = () => change('/reopen')
</script>

<template>
  <div class="grid grid-cols-1 gap-5">
    <RouterLink :to="{ name: 'periods' }" class="justify-self-start py-1 text-sm font-medium text-brand underline-offset-4 hover:underline">Voltar para fechamentos</RouterLink>
    <UiAlert v-if="state.error && !(period && review)" tone="error">{{ state.error }}</UiAlert>
    <template v-if="period && review">
      <header>
        <h1 class="text-2xl font-bold tabular-nums">{{ formatCompetence(period.competence) }}</h1>
        <p class="mt-1 text-xl font-semibold tabular-nums">{{ formatMoney(review.totalAmount) }}</p>
        <p class="mt-1 text-sm text-muted">
          <template v-if="period.closedAt">Fechado por {{ period.closedByName ?? 'usuário removido' }} em {{ formatDateTime(period.closedAt) }}.</template>
          <template v-else>Mês aberto.</template>
        </p>
      </header>

      <UiAlert v-if="period.changedAfterClosing">
        {{ countNotes(period.changedAfterClosing) }} {{ period.changedAfterClosing === 1 ? 'chegou ou mudou' : 'chegaram ou mudaram' }} depois do fechamento.
        O pacote entregue continua igual. Para incluir as novidades, reabra e feche o mês de novo.
      </UiAlert>

      <UiCard title="Notas do mês">
        <dl class="grid gap-2">
          <div v-for="[label, value] in totals" :key="label" class="flex justify-between gap-4">
            <dt class="text-muted">{{ label }}</dt>
            <dd class="font-medium tabular-nums">{{ value }}</dd>
          </div>
        </dl>
        <RouterLink :to="documents" class="mt-3 inline-block py-1 text-sm font-medium text-brand underline-offset-4 hover:underline">Ver notas do mês</RouterLink>
      </UiCard>

      <UiCard v-if="review.pending.length" :title="`Pendências em ${countNotes(review.pendingDocumentCount)}`">
        <ul class="grid gap-2">
          <li v-for="p in review.pending" :key="p.code" class="flex justify-between gap-4">
            <span>{{ pendingLabel(p.code) }}</span><span class="font-medium tabular-nums">{{ p.documentCount }}</span>
          </li>
        </ul>
        <p class="mt-3 text-sm text-muted">Uma nota pode ter mais de uma pendência. O pacote traz a lista completa.</p>
      </UiCard>

      <UiCard v-if="review.issuers.length" title="Por emitente">
        <ul class="-my-2 divide-y divide-line">
          <li v-for="(i, n) in review.issuers" :key="n" class="flex justify-between gap-4 py-3">
            <div class="min-w-0">
              <p class="font-medium break-words">{{ i.name ?? 'Emitente não informado' }}</p>
              <p class="text-sm text-muted">{{ i.taxId ? `${formatTaxId(i.taxId)} · ` : '' }}{{ countNotes(i.documentCount) }}</p>
            </div>
            <p class="shrink-0 font-medium tabular-nums">{{ formatMoney(i.totalAmount) }}</p>
          </li>
        </ul>
      </UiCard>

      <UiCard v-if="review.taxes.length" title="Tributos declarados">
        <dl class="grid gap-2">
          <div v-for="t in review.taxes" :key="t.tax" class="flex justify-between gap-4">
            <dt>{{ taxLabel(t.tax) }}</dt>
            <dd class="font-medium tabular-nums">{{ formatMoney(t.amount) }}</dd>
          </div>
        </dl>
        <p class="mt-3 border-t border-line pt-3 text-sm text-muted">Somas do que as notas declaram. Não são créditos: qualquer aproveitamento depende de análise contábil.</p>
      </UiCard>

      <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
      <UiCard v-if="canClose && period.status === 'open' && review.documentCount" title="Fechar o mês">
        <p class="text-sm text-muted">O fechamento gera o pacote para a contabilidade e bloqueia a edição das notas. É possível reabrir depois.</p>
        <label v-if="review.pendingDocumentCount" class="mt-3 flex min-h-11 cursor-pointer items-center gap-3">
          <input v-model="acknowledged" type="checkbox" class="size-5 shrink-0 accent-brand" />
          <span>Fechar mesmo com pendências em {{ countNotes(review.pendingDocumentCount) }}</span>
        </label>
        <UiButton class="mt-4" :busy="state.busy" :disabled="review.pendingDocumentCount > 0 && !acknowledged" @click="close">Fechar e gerar pacote</UiButton>
      </UiCard>
      <UiCard v-else-if="canClose && period.status === 'closed'" title="Reabrir o mês">
        <p class="text-sm text-muted">Libera a edição das notas. Os pacotes gerados não mudam, e o próximo fechamento cria uma nova versão.</p>
        <UiButton variant="secondary" class="mt-4" :busy="state.busy" @click="reopen">Reabrir</UiButton>
      </UiCard>

      <PackagesCard :key="period.closedAt ?? ''" :period-id="period.id" />
    </template>
  </div>
</template>
