<script setup lang="ts">
import { useRouter } from 'vue-router'
import { UiAlert, UiButton, UiCard } from '@notax/ui'
import { pending } from '../../lib/captures'
import { confirmAction } from '../../lib/dialog'
import { platform } from '../../lib/platform'
import { logout } from '../../lib/session'

const router = useRouter()
async function leave() {
  const left = await confirmAction({ title: 'Sair da conta?', text: 'Para voltar, será preciso informar o e-mail e a senha.', confirm: 'Sair' }, logout)
  if (left) await router.push({ name: 'login' })
}
</script>

<template>
  <UiCard title="Sair da conta">
    <p v-if="platform.native" class="mb-4 text-sm break-all text-muted">Servidor: {{ platform.native.server }}</p>
    <UiAlert v-if="pending.length" tone="warning" class="mb-4">Há capturas neste aparelho que ainda não chegaram ao servidor. Se você sair, elas ficam guardadas até entrar de novo com esta conta.</UiAlert>
    <UiButton variant="secondary" @click="leave">Sair</UiButton>
  </UiCard>
</template>
