<script setup lang="ts">
import { ref } from 'vue'
import { UiAlert, UiButton, UiCard } from '@notax/ui'
import { api } from '../../lib/api'
import { roleLabels } from '../../lib/labels'
import { session, workspace } from '../../lib/session'
import { useAction } from '../../lib/useAction'

const sent = ref(false)
const { state, run } = useAction()
const resend = () =>
  run(async () => {
    await api('POST', '/auth/email-verification')
    sent.value = true
  })
</script>

<template>
  <div class="grid grid-cols-1 gap-5">
    <header>
      <h1 class="text-2xl font-bold">Olá, {{ session.user?.name }}</h1>
      <RouterLink v-if="session.user?.systemRole === 'develop'" :to="{ name: 'develop' }" class="inline-block py-1 text-sm font-medium text-brand underline-offset-4 hover:underline">Administrar a instalação</RouterLink>
    </header>
    <UiAlert v-if="session.user && !session.user.emailVerified">
      <p>Confirme seu e-mail pelo link enviado para <strong class="break-all">{{ session.user.email }}</strong>.</p>
      <p v-if="sent" class="mt-2 font-medium">Link enviado novamente.</p>
      <UiButton v-else variant="secondary" class="mt-3" :busy="state.busy" @click="resend">Reenviar link</UiButton>
      <p v-if="state.error" class="mt-2 text-danger">{{ state.error }}</p>
    </UiAlert>
    <UiCard v-if="workspace" :title="workspace.name">
      <p class="text-sm text-muted">Seu papel: {{ roleLabels[workspace.role] }}</p>
      <div class="mt-4 flex flex-wrap gap-3">
        <UiButton v-if="workspace.role !== 'viewer'" @click="$router.push({ name: 'capture' })">Capturar nota</UiButton>
        <UiButton variant="secondary" @click="$router.push({ name: 'documents' })">Ver cupons</UiButton>
      </div>
    </UiCard>
    <UiAlert v-else>Você não participa de nenhum workspace. Crie um em Configurações.</UiAlert>
  </div>
</template>
