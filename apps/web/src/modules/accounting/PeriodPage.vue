<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { UiAlert, UiButton, UiCard } from '@notax/ui'
import LoadingShimmer from '../../components/LoadingShimmer.vue'
import StatusPill from '../../components/StatusPill.vue'
import TabBar from '../../components/TabBar.vue'
import { api, ApiError, type AccountingPackage, type FiscalPeriod, type FiscalPeriodReview } from '../../lib/api'
import { confirmAction } from '../../lib/dialog'
import { countNotes, competenceTitle, formatDateTime, formatMoney } from '../../lib/labels'
import { forget, live, one } from '../../lib/live'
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
  // O fechamento envia a revisão desta conferência: se algo mudou depois dela, a API o recusa.
  await Promise.all([
    live(one<FiscalPeriodReview>(`${base}/summary`), (r) => {
      review.value = r
      acknowledged.value = false
    }),
    live(one<FiscalPeriod>(base), (p) => void (period.value = p)),
  ])
}
onMounted(() => run(load))

/** O pacote é gerado no servidor. A tela só acompanha: sair dela não interrompe nada. */
const statusLabel = computed(() => ({ open: 'Aberto', closing: 'Fechando', closed: 'Fechado' })[period.value?.status ?? 'open'])
const progress = computed(() => (period.value?.documentCount ? Math.min(100, Math.floor((period.value.closingDone / period.value.documentCount) * 100)) : 0))
let timer: ReturnType<typeof setTimeout> | undefined
let left = false
async function follow() {
  if (left || period.value?.status !== 'closing') return
  let delay = 1500
  try {
    const now = await api<FiscalPeriod>('GET', base)
    if (now.status === 'closing') period.value = now
    else {
      forget() // o servidor terminou: o que estava guardado é de antes
      await load()
    }
  } catch {
    delay = 5000 // sem conexão: a geração continua no servidor
  }
  if (!left && period.value?.status === 'closing') timer = setTimeout(follow, delay)
}
watch(() => period.value?.status, (s) => s === 'closing' && follow())
onBeforeUnmount(() => {
  left = true
  clearTimeout(timer)
})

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
const reopen = async () => {
  const closing = period.value?.status === 'closing'
  const yes = await confirmAction(
    closing
      ? { title: 'Cancelar o fechamento?', text: 'O mês volta a ficar aberto e o pacote não é gerado.', confirm: 'Cancelar fechamento', cancel: 'Voltar' }
      : { title: 'Reabrir o mês?', text: 'As notas voltam a poder ser editadas. O pacote já gerado não muda.', confirm: 'Reabrir' },
    async () => {},
  )
  if (yes) await change('/reopen')
}
</script>

<template>
  <div class="grid grid-cols-1 gap-4">
    <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
    <LoadingShimmer v-if="!(period && review) && !state.error" kind="detail" :count="5" />
    <template v-if="period && review">
      <Teleport defer to="#page-heading">
        <div class="flex flex-col md:flex-row md:items-center md:justify-between md:gap-6">
          <h1 class="text-lg leading-tight font-bold tabular-nums md:text-2xl">{{ competenceTitle(period.competence) }}</h1>
          <p class="flex shrink-0 items-center gap-2 md:gap-3">
            <span class="text-sm font-semibold tabular-nums md:text-xl">{{ formatMoney(review.totalAmount) }}</span>
            <StatusPill :tone="({ open: 'neutral', closing: 'info', closed: 'success' } as const)[period.status]">{{ statusLabel }}</StatusPill>
          </p>
        </div>
      </Teleport>

      <UiAlert v-if="period.changedAfterClosing" tone="warning">
        {{ countNotes(period.changedAfterClosing) }} {{ period.changedAfterClosing === 1 ? 'chegou ou mudou' : 'chegaram ou mudaram' }} depois do fechamento.
        O pacote entregue continua igual. Para incluir as novidades, reabra e feche o mês de novo.
      </UiAlert>

      <UiAlert v-if="period.status === 'open' && period.closingError" tone="error">O último fechamento não terminou. {{ period.closingError }}</UiAlert>

      <TabBar v-model="tab" :tabs="tabs" label="Detalhes do mês" />
      <!-- Os painéis continuam montados: trocar de aba não perde o que foi digitado. -->
      <div v-show="tab === 'resumo'" id="painel-resumo" role="tabpanel" aria-labelledby="aba-resumo" class="grid grid-cols-1 gap-4 lg:grid-cols-2">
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
        <UiCard v-if="period.status === 'closing'" title="Gerando o pacote">
          <p class="text-sm text-muted">Você pode sair desta tela: a geração continua no servidor. Até terminar, as notas do mês não podem ser editadas.</p>
          <div role="progressbar" aria-label="Geração do pacote" aria-valuemin="0" aria-valuemax="100" :aria-valuenow="progress" class="mt-4 h-2.5 overflow-hidden rounded-full bg-line">
            <div class="h-full rounded-full bg-brand transition-[width] duration-500" :style="{ width: `${progress}%` }" />
          </div>
          <p class="mt-2 text-sm tabular-nums">{{ period.closingDone.toLocaleString('pt-BR') }} de {{ countNotes(period.documentCount) }} ({{ progress }}%)</p>
          <UiButton v-if="canManage" variant="secondary" class="mt-4 w-full sm:w-auto" :busy="state.busy" @click="reopen">Cancelar</UiButton>
        </UiCard>
        <UiCard v-else-if="canManage && period.status === 'open' && review.documentCount" title="Fechar o mês">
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
