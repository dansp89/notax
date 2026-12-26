<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { UiAlert, UiButton, UiInput } from '@notax/ui'
import { api } from '../../lib/api'
import { access, clearSession, loadAccess } from '../../lib/session'
import { useAction } from '../../lib/useAction'
import { linkToken } from './linkToken'

const password = ref('')
const done = ref(false)
const { state, run } = useAction()
// Sem resposta, só o atalho para pedir outro link deixa de aparecer.
onMounted(() => loadAccess().catch(() => undefined))

const submit = () =>
  run(async () => {
    await api('POST', '/auth/password-reset/confirm', { token: linkToken.value, password: password.value })
    clearSession()
    done.value = true
  })
</script>

<template>
  <form class="grid gap-4" novalidate @submit.prevent="submit">
    <h1 class="text-2xl font-bold">Criar nova senha</h1>
    <template v-if="done">
      <UiAlert tone="success">Senha alterada. Todas as sessões anteriores foram encerradas.</UiAlert>
      <RouterLink :to="{ name: 'login' }" class="py-2 text-sm font-medium text-brand underline-offset-4 hover:underline">Entrar</RouterLink>
    </template>
    <template v-else-if="linkToken">
      <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
      <UiInput v-model="password" label="Nova senha" type="password" autocomplete="new-password" hint="Use pelo menos 10 caracteres." :error="state.fields.password" />
      <UiButton type="submit" :busy="state.busy">Salvar senha</UiButton>
    </template>
    <UiAlert v-else tone="error">Este link está incompleto. Abra o link recebido por e-mail.</UiAlert>
    <RouterLink v-if="!done && access.passwordResetEnabled" :to="{ name: 'forgot' }" class="py-2 text-sm font-medium text-brand underline-offset-4 hover:underline">Pedir novo link</RouterLink>
  </form>
</template>
