<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { UiAlert, UiButton, UiCard } from '@notax/ui'
import { api, ApiError, type AccountingPackage, type FiscalPeriod, type FiscalPeriodReview } from '../../lib/api'
import { countNotes, formatCompetence, formatDateTime, formatMoney } from '../../lib/labels'
import { workspace } from '../../lib/session'
import { useAction } from '../../lib/useAction'
import PackagesCard from './PackagesCard.vue'
import SharesCard from './SharesCard.vue'
import SummaryCards from './SummaryCards.vue'

const props = defineProps<{ id: string }>()
const base = `/fiscal-periods/${encodeURIComponent(props.id)}`
const period = ref<FiscalPeriod>()
const review = ref<FiscalPeriodReview>()
const acknowledged = ref(false)
const sharing = ref<AccountingPackage>() // pacote escolhido para compartilhar
const { state, run } = useAction()

const canManage = computed(() => workspace.value?.role === 'owner' || workspace.value?.role === 'admin')
const documents = computed(() => ({ name: 'documents', query: { competence: period.value?.competence } }))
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

      <SummaryCards :summary="review">
        <RouterLink :to="documents" class="mt-3 inline-block py-1 text-sm font-medium text-brand underline-offset-4 hover:underline">Ver notas do mês</RouterLink>
      </SummaryCards>

      <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
      <UiCard v-if="canManage && period.status === 'open' && review.documentCount" title="Fechar o mês">
        <p class="text-sm text-muted">O fechamento gera o pacote para a contabilidade e bloqueia a edição das notas. É possível reabrir depois.</p>
        <label v-if="review.pendingDocumentCount" class="mt-3 flex min-h-11 cursor-pointer items-center gap-3">
          <input v-model="acknowledged" type="checkbox" class="size-5 shrink-0 accent-brand" />
          <span>Fechar mesmo com pendências em {{ countNotes(review.pendingDocumentCount) }}</span>
        </label>
        <UiButton class="mt-4" :busy="state.busy" :disabled="review.pendingDocumentCount > 0 && !acknowledged" @click="close">Fechar e gerar pacote</UiButton>
      </UiCard>
      <UiCard v-else-if="canManage && period.status === 'closed'" title="Reabrir o mês">
        <p class="text-sm text-muted">Libera a edição das notas. Os pacotes gerados não mudam, e o próximo fechamento cria uma nova versão.</p>
        <UiButton variant="secondary" class="mt-4" :busy="state.busy" @click="reopen">Reabrir</UiButton>
      </UiCard>

      <PackagesCard :key="period.closedAt ?? ''" :period-id="period.id" :can-share="canManage" @share="sharing = $event" />
      <SharesCard v-if="canManage" :period-id="period.id" :package="sharing" @done="sharing = undefined" />
    </template>
  </div>
</template>
