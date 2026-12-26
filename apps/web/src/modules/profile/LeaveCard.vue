<script setup lang="ts">
import { useRouter } from 'vue-router'
import { UiAlert, UiButton, UiCard } from '@notax/ui'
import { pending } from '../../lib/captures'
import { platform } from '../../lib/platform'
import { logout } from '../../lib/session'
import { useAction } from '../../lib/useAction'

const router = useRouter()
const { state, run } = useAction()
const leave = () =>
  run(async () => {
    await logout()
    await router.push({ name: 'login' })
  })
</script>

<template>
  <UiCard title="Sair da conta">
    <p v-if="platform.native" class="mb-4 text-sm break-all text-muted">Servidor: {{ platform.native.server }}</p>
    <UiAlert v-if="pending.length" class="mb-4">Há capturas neste aparelho que ainda não chegaram ao servidor. Se você sair, elas ficam guardadas até entrar de novo com esta conta.</UiAlert>
    <UiAlert v-if="state.error" tone="error" class="mb-4">{{ state.error }}</UiAlert>
    <UiButton variant="secondary" :busy="state.busy" @click="leave">Sair</UiButton>
  </UiCard>
</template>
