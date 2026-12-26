<script setup lang="ts">
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { UiAlert, UiButton, UiCard } from '@notax/ui'
import ListGroup from '../../components/ListGroup.vue'
import NavRow from '../../components/NavRow.vue'
import { pending } from '../../lib/captures'
import { platform } from '../../lib/platform'
import { logout, session, workspace } from '../../lib/session'
import { useAction } from '../../lib/useAction'
import MembersCard from './MembersCard.vue'
import SessionsCard from './SessionsCard.vue'
import WorkspaceCard from './WorkspaceCard.vue'

const router = useRouter()
const canAudit = computed(() => !!workspace.value && ['owner', 'admin'].includes(workspace.value.role))
const { state, run } = useAction()
const leave = () =>
  run(async () => {
    await logout()
    await router.push({ name: 'login' })
  })
</script>

<template>
  <div class="grid grid-cols-1 gap-5">
    <ListGroup v-if="session.user?.systemRole === 'develop' || canAudit">
      <NavRow v-if="session.user?.systemRole === 'develop'" :to="{ name: 'develop' }" icon="shield" title="Instalação" text="Contas e configurações globais" />
      <NavRow v-if="canAudit" :to="{ name: 'audit' }" icon="history" title="Auditoria" text="Quem capturou, alterou e baixou notas" />
    </ListGroup>
    <WorkspaceCard :key="`w-${session.workspaceId}`" />
    <MembersCard v-if="workspace" :key="`m-${session.workspaceId}`" :workspace="workspace" />
    <SessionsCard />
    <UiCard title="Conta">
      <p class="mb-4 text-sm break-all text-muted">{{ session.user?.email }}<template v-if="platform.native"><br />{{ platform.native.server }}</template></p>
      <UiAlert v-if="pending.length" class="mb-4">Há capturas neste aparelho que ainda não chegaram ao servidor. Se você sair, elas ficam guardadas até entrar de novo com esta conta.</UiAlert>
      <UiAlert v-if="state.error" tone="error" class="mb-4">{{ state.error }}</UiAlert>
      <UiButton variant="secondary" :busy="state.busy" @click="leave">Sair</UiButton>
    </UiCard>
  </div>
</template>
