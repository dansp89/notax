<script setup lang="ts">
import { useRouter } from 'vue-router'
import { UiAlert, UiButton, UiCard } from '@notax/ui'
import { api } from '../../lib/api'
import { clearSession, session, workspace } from '../../lib/session'
import { useAction } from '../../lib/useAction'
import MembersCard from './MembersCard.vue'
import SessionsCard from './SessionsCard.vue'
import ThemeCard from './ThemeCard.vue'
import WorkspaceCard from './WorkspaceCard.vue'

const router = useRouter()
const { state, run } = useAction()
const logout = () =>
  run(async () => {
    await api('POST', '/auth/logout')
    clearSession()
    await router.push({ name: 'login' })
  })
</script>

<template>
  <div class="grid grid-cols-1 gap-5">
    <h1 class="text-2xl font-bold">Configurações</h1>
    <UiCard v-if="session.user?.systemRole === 'develop'" title="Instalação">
      <p class="mb-4 text-sm text-muted">Sua conta é a develop: acessa todos os workspaces e administra contas e configurações globais.</p>
      <UiButton variant="secondary" @click="router.push({ name: 'develop' })">Administrar</UiButton>
    </UiCard>
    <WorkspaceCard :key="`w-${session.workspaceId}`" />
    <MembersCard v-if="workspace" :key="`m-${session.workspaceId}`" :workspace="workspace" />
    <UiCard v-if="workspace && ['owner', 'admin'].includes(workspace.role)" title="Auditoria">
      <p class="mb-4 text-sm text-muted">Veja quem capturou, alterou e baixou notas neste workspace.</p>
      <UiButton variant="secondary" @click="router.push({ name: 'audit' })">Ver registros</UiButton>
    </UiCard>
    <ThemeCard />
    <SessionsCard />
    <UiCard title="Conta">
      <p class="mb-4 text-sm break-all text-muted">{{ session.user?.email }}</p>
      <UiAlert v-if="state.error" tone="error" class="mb-4">{{ state.error }}</UiAlert>
      <UiButton variant="secondary" :busy="state.busy" @click="logout">Sair</UiButton>
    </UiCard>
  </div>
</template>
