<script setup lang="ts">
import { ref } from 'vue'
import { UiAlert, UiButton } from '@notax/ui'
import { api } from '../../lib/api'
import { session } from '../../lib/session'
import { useAction } from '../../lib/useAction'
import { linkToken } from './linkToken'

/** "change" confirma a troca de e-mail pedida no perfil. */
const props = defineProps<{ change?: boolean }>()
const done = ref(false)
const { state, run } = useAction()

// Exige um clique para que leitores automáticos de e-mail não consumam o link.
const confirm = () =>
  run(async () => {
    await api('POST', props.change ? '/auth/email-change/confirm' : '/auth/email-verification/confirm', { token: linkToken.value })
    session.loaded = false
    done.value = true
  })
</script>

<template>
  <div class="grid gap-4">
    <h1 class="text-2xl font-bold">{{ change ? 'Confirmar novo e-mail' : 'Confirmar e-mail' }}</h1>
    <UiAlert v-if="done" tone="success">{{ change ? 'E-mail alterado. Use o novo endereço para entrar.' : 'E-mail confirmado.' }}</UiAlert>
    <template v-else-if="linkToken">
      <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
      <UiButton :busy="state.busy" @click="confirm">{{ change ? 'Usar este e-mail' : 'Confirmar meu e-mail' }}</UiButton>
    </template>
    <UiAlert v-else tone="error">Este link está incompleto. Abra o link recebido por e-mail.</UiAlert>
    <RouterLink :to="{ name: 'home' }" class="py-2 text-sm font-medium text-brand underline-offset-4 hover:underline">Ir para o NotaX</RouterLink>
  </div>
</template>
