<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { UiAlert, UiButton } from '@notax/ui'
import LoadingShimmer from '../../components/LoadingShimmer.vue'
import AppIcon from '../../components/AppIcon.vue'
import ListGroup from '../../components/ListGroup.vue'
import ListSection from '../../components/ListSection.vue'
import NavRow from '../../components/NavRow.vue'
import { api, type DocumentSummary, type FiscalPeriod, type Page } from '../../lib/api'
import { countNotes, formatCompetence, formatMoney } from '../../lib/labels'
import { pending } from '../../lib/captures'
import { live, one } from '../../lib/live'
import { session, workspace } from '../../lib/session'
import { useAction } from '../../lib/useAction'
import { prefetchDocuments, prefetchPeriods } from '../../lib/warm'
import DocumentRow from '../documents/DocumentRow.vue'

const sent = ref(false)
const period = ref<FiscalPeriod>()
const recent = ref<DocumentSummary[]>([])
const { state, run } = useAction()
const summary = useAction()
const manages = computed(() => !!session.user?.systemRole || ['owner', 'admin'].includes(workspace.value?.role ?? ''))
const canCapture = computed(() => workspace.value && workspace.value.role !== 'viewer')
const resend = () =>
  run(async () => {
    await api('POST', '/auth/email-verification')
    sent.value = true
  })
onMounted(() => {
  if (!workspace.value) return
  void summary.run(async () => {
    await Promise.all([
      live(one<Page<FiscalPeriod>>('/fiscal-periods?limit=1'), ({ items }) => {
        period.value = items[0]
        prefetchPeriods(items)
      }),
      live(one<Page<DocumentSummary>>('/nfce/documents?limit=5'), ({ items }) => {
        recent.value = items
        prefetchDocuments(items)
      }),
    ])
  })
})
</script>

<template>
  <div class="grid grid-cols-1 gap-5">
    <header class="px-1">
      <h1 class="text-2xl font-bold tracking-tight break-words">Olá, {{ session.user?.name }}</h1>
      <p v-if="workspace" class="truncate text-muted">{{ workspace.name }}</p>
    </header>
    <UiAlert v-if="session.user && !session.user.emailVerified" tone="warning">
      <p>Confirme seu e-mail pelo link enviado para <strong class="break-all">{{ session.user.email }}</strong>.</p>
      <p v-if="sent" class="mt-2 font-medium">Link enviado novamente.</p>
      <UiButton v-else variant="secondary" class="mt-3" :busy="state.busy" @click="resend">Reenviar link</UiButton>
      <p v-if="state.error" class="mt-2 text-danger">{{ state.error }}</p>
    </UiAlert>
    <template v-if="workspace">
      <RouterLink
        v-if="canCapture"
        :to="{ name: 'capture' }"
        class="flex items-center gap-4 rounded-3xl bg-brand p-5 text-on-brand shadow-float transition active:scale-[.98] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand"
      >
        <span class="grid size-14 shrink-0 place-items-center rounded-2xl bg-on-brand/15"><AppIcon name="scan" class="!size-8" /></span>
        <span>
          <span class="block text-lg font-bold">Capturar nota</span>
          <span class="block text-sm">QR Code ou chave de acesso</span>
        </span>
      </RouterLink>
      <ListGroup v-if="pending.length">
        <NavRow :to="{ name: 'capture' }" icon="cloud" :title="pending.length === 1 ? '1 captura no aparelho' : `${pending.length} capturas no aparelho`" text="Ainda não chegaram ao servidor" />
      </ListGroup>
      <RouterLink
        v-if="period"
        :to="{ name: 'period', params: { id: period.id } }"
        class="rounded-2xl bg-surface p-5 shadow-card transition active:scale-[.98] focus-visible:outline-2 focus-visible:outline-brand"
      >
        <span class="block text-sm text-muted">Compras de {{ formatCompetence(period.competence) }}</span>
        <span class="mt-1 block text-3xl font-bold tracking-tight tabular-nums">{{ Number(period.totalAmount) ? formatMoney(period.totalAmount) : 'Sem valores' }}</span>
        <span class="mt-1 block text-sm text-muted">{{ countNotes(period.documentCount) }} · {{ { open: 'Mês aberto', closing: 'Fechando o mês', closed: 'Mês fechado' }[period.status] }}</span>
      </RouterLink>
      <ListGroup v-if="period">
        <NavRow :to="{ name: 'metrics' }" icon="chart" title="Métricas" text="Valores por mês, por ano e por loja" />
      </ListGroup>
      <LoadingShimmer v-else-if="summary.state.busy" />
      <UiAlert v-if="summary.state.error" tone="error">{{ summary.state.error }}</UiAlert>
      <LoadingShimmer v-if="summary.state.busy && !recent.length" kind="rows" :count="5" />
      <section v-if="recent.length" aria-labelledby="recentes">
        <div class="mb-2 flex items-center justify-between px-1">
          <h2 id="recentes" class="font-semibold">Últimas notas</h2>
          <RouterLink :to="{ name: 'documents' }" class="py-2 text-sm font-medium text-brand">Ver todas</RouterLink>
        </div>
        <ListGroup tag="ul"><li v-for="d in recent" :key="d.id"><DocumentRow :document="d" /></li></ListGroup>
      </section>
      <ListSection v-if="manages" title="Gestão">
        <li><NavRow :to="{ name: 'workspaces' }" icon="building" title="Workspaces" text="Empresas, pessoas e auditoria de cada um" /></li>
        <li><NavRow :to="{ name: 'users' }" icon="users" title="Usuários" text="Cadastrar pessoas e liberar acessos" /></li>
      </ListSection>
    </template>
    <UiAlert v-else>Você não participa de nenhum workspace. <RouterLink :to="{ name: 'workspace-new' }" class="font-medium text-brand underline">Criar o primeiro</RouterLink></UiAlert>
  </div>
</template>
