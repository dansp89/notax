<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { UiAlert, UiButton, UiCard } from '@notax/ui'
import StatusPill from '../../components/StatusPill.vue'
import TabBar from '../../components/TabBar.vue'
import { api, ApiError, type AccountingPackage, type FiscalPeriod, type FiscalPeriodReview } from '../../lib/api'
import { countNotes, competenceTitle, formatDateTime, formatMoney } from '../../lib/labels'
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
type Tab = 'resumo' | 'lojas' | 'exportar' | 'contador'
const tab = ref<Tab>('resumo')
const tabs = computed(() => {
  const all: { id: Tab; label: string; show: boolean }[] = [
    { id: 'resumo', label: 'Resumo', show: true },
    { id: 'lojas', label: `Lojas (${review.value?.issuers.length})`, show: !!review.value?.issuers.length },
    { id: 'exportar', label: 'Exportar', show: true },
    { id: 'contador', label: 'Contador', show: canManage.value },
  ]
  return all.filter((t) => t.show)
})
function share(item: AccountingPackage) {
  tab.value = 'contador'
  sharing.value = item
}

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
  <div class="grid grid-cols-1 gap-4">
    <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
    <template v-if="period && review">
      <Teleport defer to="#page-heading">
        <div class="flex flex-col md:flex-row md:items-center md:justify-between md:gap-6">
          <h1 class="text-lg leading-tight font-bold tabular-nums md:text-2xl">{{ competenceTitle(period.competence) }}</h1>
          <p class="flex shrink-0 items-center gap-2 md:gap-3">
            <span class="text-sm font-semibold tabular-nums md:text-xl">{{ formatMoney(review.totalAmount) }}</span>
            <StatusPill :tone="period.status === 'closed' ? 'brand' : 'neutral'">{{ period.status === 'closed' ? 'Fechado' : 'Aberto' }}</StatusPill>
          </p>
        </div>
      </Teleport>

      <UiAlert v-if="period.changedAfterClosing">
        {{ countNotes(period.changedAfterClosing) }} {{ period.changedAfterClosing === 1 ? 'chegou ou mudou' : 'chegaram ou mudaram' }} depois do fechamento.
        O pacote entregue continua igual. Para incluir as novidades, reabra e feche o mês de novo.
      </UiAlert>

      <TabBar v-model="tab" :tabs="tabs" label="Detalhes do mês" />
      <!-- Os painéis continuam montados: trocar de aba não perde o que foi digitado. -->
      <div v-show="tab === 'resumo'" id="painel-resumo" role="tabpanel" aria-labelledby="aba-resumo" class="grid grid-cols-1 items-start gap-4 lg:grid-cols-2">
        <SummaryCards :summary="review" section="totals">
          <div class="mt-5 flex flex-wrap items-center gap-x-6 gap-y-3">
            <UiButton @click="tab = 'exportar'">{{ period.status === 'open' && canManage ? 'Fechar e exportar' : 'Exportar' }}</UiButton>
            <RouterLink :to="documents" class="inline-block py-2 text-sm font-medium text-brand underline-offset-4 hover:underline">Ver notas do mês</RouterLink>
          </div>
        </SummaryCards>
      </div>
      <div v-if="review.issuers.length" v-show="tab === 'lojas'" id="painel-lojas" role="tabpanel" aria-labelledby="aba-lojas">
        <SummaryCards :summary="review" section="issuers" />
      </div>
      <div v-show="tab === 'exportar'" id="painel-exportar" role="tabpanel" aria-labelledby="aba-exportar" class="grid grid-cols-1 gap-4">
        <UiCard v-if="canManage && period.status === 'open' && review.documentCount" title="Fechar o mês">
          <p class="text-sm text-muted">O fechamento gera o ZIP para a contabilidade e bloqueia a edição das notas. É possível reabrir depois.</p>
          <label v-if="review.pendingDocumentCount" class="mt-3 flex min-h-11 cursor-pointer items-center gap-3">
            <input v-model="acknowledged" type="checkbox" class="size-5 shrink-0 accent-brand" />
            <span>Fechar mesmo com pendências em {{ countNotes(review.pendingDocumentCount) }}</span>
          </label>
          <UiButton class="mt-4 w-full sm:w-auto" :busy="state.busy" :disabled="review.pendingDocumentCount > 0 && !acknowledged" @click="close">Fechar e gerar pacote</UiButton>
        </UiCard>
        <UiAlert v-else-if="period.status === 'open'">{{ review.documentCount ? 'O mês ainda está aberto. O proprietário ou um administrador pode fechá-lo para gerar o ZIP.' : 'Este mês ainda não tem notas para exportar.' }}</UiAlert>
        <PackagesCard :key="period.closedAt ?? ''" :period-id="period.id" :can-share="canManage" @share="share" />
        <UiCard v-if="period.status === 'closed'" title="Mês fechado">
          <p class="text-sm text-muted">Fechado por {{ period.closedByName ?? 'usuário removido' }} em {{ formatDateTime(period.closedAt!) }}.</p>
          <template v-if="canManage">
            <p class="mt-1 text-sm text-muted">Reabrir libera a edição das notas. Os pacotes gerados não mudam, e o próximo fechamento cria uma nova versão.</p>
            <UiButton variant="secondary" class="mt-4 w-full sm:w-auto" :busy="state.busy" @click="reopen">Reabrir</UiButton>
          </template>
        </UiCard>
      </div>
      <div v-if="canManage" v-show="tab === 'contador'" id="painel-contador" role="tabpanel" aria-labelledby="aba-contador">
        <SharesCard :period-id="period.id" :package="sharing" @done="sharing = undefined" />
      </div>
    </template>
  </div>
</template>
