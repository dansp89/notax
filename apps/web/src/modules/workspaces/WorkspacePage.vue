<script setup lang="ts">
import { computed, defineAsyncComponent } from 'vue'
import { UiAlert, UiButton } from '@notax/ui'
import WorkspaceBadge from '../../components/WorkspaceBadge.vue'
import type { Panel } from '../../components/PanelCards.vue'
import StatusPill from '../../components/StatusPill.vue'
import TabbedPanels from '../../components/TabbedPanels.vue'
import { roleLabels } from '../../lib/labels'
import { selectWorkspace, session } from '../../lib/session'
import GeneralCard from './GeneralCard.vue'

const MembersCard = defineAsyncComponent(() => import('../users/MembersCard.vue'))
const DistributionCard = defineAsyncComponent(() => import('./DistributionCard.vue'))
const PdfOptionsCard = defineAsyncComponent(() => import('./PdfOptionsCard.vue'))
const AuditList = defineAsyncComponent(() => import('../audit/AuditList.vue'))

const props = defineProps<{ id: string; tab?: string }>()
const workspace = computed(() => session.workspaces.find((w) => w.id === props.id))
const panels = computed<Panel[]>(() => {
  const own = { workspaceId: props.id }
  return [
    { id: 'geral', label: 'Geral', cards: [{ is: GeneralCard, props: own }] },
    { id: 'pessoas', label: 'Pessoas', cards: [{ is: MembersCard, props: own }] },
    ...(['owner', 'admin'].includes(workspace.value?.role ?? '')
      ? [
          { id: 'busca', label: 'Busca automática', cards: [{ is: DistributionCard, props: own }] },
          { id: 'pdf', label: 'PDF', cards: [{ is: PdfOptionsCard, props: own }] },
          { id: 'auditoria', label: 'Auditoria', cards: [{ is: AuditList, props: own }] },
        ]
      : []),
  ]
})
</script>

<template>
  <div v-if="workspace" class="grid grid-cols-1 gap-5">
    <header class="flex flex-wrap items-center gap-x-4 gap-y-3 px-1">
      <WorkspaceBadge :workspace="workspace" class="!size-14 text-xl" />
      <div class="min-w-0 flex-1 basis-48">
        <h1 class="text-xl font-bold break-words">{{ workspace.name }}</h1>
        <p class="text-sm text-muted">{{ roleLabels[workspace.role] }}</p>
      </div>
      <StatusPill v-if="workspace.id === session.workspaceId" tone="brand">Em uso</StatusPill>
      <UiButton v-else variant="secondary" @click="selectWorkspace(workspace.id)">Usar este workspace</UiButton>
    </header>
    <TabbedPanels :panels="panels" :tab="tab" label="Workspace" route="workspace" :params="{ id }" />
  </div>
  <UiAlert v-else>
    Você não tem acesso a este workspace.
    <RouterLink :to="{ name: 'workspaces' }" class="font-medium text-brand underline">Ver workspaces</RouterLink>
  </UiAlert>
</template>
