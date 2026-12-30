<script setup lang="ts">
import { onMounted } from 'vue'
import { UiAlert, UiButton, UiCard } from '@notax/ui'
import { api, download, type SharedDocument, type SharedPackage } from '../../lib/api'
import { confirmAction } from '../../lib/dialog'
import { formatCompetence, formatDate, formatDateTime, formatMoney, issuerLabel } from '../../lib/labels'
import { useAction } from '../../lib/useAction'
import { usePagedList } from '../../lib/usePagedList'
import SummaryCards from '../accounting/SummaryCards.vue'

const props = defineProps<{ shared: SharedPackage }>()
const emit = defineEmits<{ left: [] }>()
const { items, cursor, state: list, reload, more } = usePagedList<SharedDocument>(() => '/public/accounting-package/documents')
const { state, run } = useAction()
onMounted(reload)

const save = () => run(() => download('/public/accounting-package/download', props.shared.fileName))
async function leave() {
  const left = await confirmAction({ title: 'Sair do pacote?', text: 'Para voltar, abra de novo o link que você recebeu.', confirm: 'Sair' }, () => api('POST', '/public/share-sessions/logout'))
  if (left) emit('left')
}
</script>

<template>
  <div class="grid grid-cols-1 gap-5">
    <header class="grid gap-1">
      <h1 class="text-2xl font-bold tabular-nums">Compras de {{ formatCompetence(shared.competence) }}</h1>
      <p class="font-medium break-words">{{ shared.workspaceName }}</p>
      <p class="text-xl font-semibold tabular-nums">{{ formatMoney(shared.summary.totalAmount) }}</p>
      <p class="text-sm text-muted">Versão {{ shared.version }}, fechada em {{ formatDateTime(shared.createdAt) }}. O link vale até {{ formatDateTime(shared.expiresAt) }}.</p>
      <div class="mt-3 flex flex-wrap gap-3">
        <UiButton :busy="state.busy" @click="save">Baixar pacote completo</UiButton>
        <UiButton variant="secondary" :disabled="state.busy" @click="leave">Sair</UiButton>
      </div>
    </header>
    <UiAlert v-if="state.error || list.error" tone="error">{{ state.error || list.error }}</UiAlert>
    <SummaryCards :summary="shared.summary" />
    <UiCard v-if="items.length" title="Notas" :aria-busy="list.busy">
      <ul class="-my-2 divide-y divide-line">
        <li v-for="d in items" :key="d.id">
          <RouterLink :to="{ name: 'portal-document', params: { id: d.id } }" class="flex items-center justify-between gap-4 rounded-xl py-3 transition active:opacity-60 focus-visible:outline-2 focus-visible:outline-brand">
            <div class="min-w-0">
              <p class="truncate font-medium">{{ issuerLabel(d) }}</p>
              <p class="text-sm text-muted">Nº {{ d.number }} · {{ d.issueDate ? formatDate(d.issueDate) : 'Sem data' }}</p>
            </div>
            <div class="shrink-0 text-right">
              <p class="font-medium tabular-nums">{{ d.totalAmount ? formatMoney(d.totalAmount) : 'Sem valor' }}</p>
              <p class="text-sm text-muted">{{ d.pending.length ? 'Com pendências' : 'Completa' }}</p>
            </div>
          </RouterLink>
        </li>
      </ul>
    </UiCard>
    <UiButton v-if="cursor" variant="secondary" class="justify-self-start" :busy="list.busy" @click="more">Carregar mais</UiButton>
  </div>
</template>
