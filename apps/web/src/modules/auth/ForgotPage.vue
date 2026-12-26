<script setup lang="ts">
import { ref } from 'vue'
import { UiAlert, UiButton, UiInput } from '@notax/ui'
import { api } from '../../lib/api'
import { useAction } from '../../lib/useAction'

const email = ref('')
const sent = ref(false)
const { state, run } = useAction()

const submit = () =>
  run(async () => {
    await api('POST', '/auth/password-reset', { email: email.value })
    sent.value = true
  })
</script>

<template>
  <form class="grid gap-4" novalidate @submit.prevent="submit">
    <h1 class="text-2xl font-bold">Recuperar acesso</h1>
    <UiAlert v-if="sent" tone="success">Se houver uma conta com este e-mail, você receberá um link para criar uma nova senha.</UiAlert>
    <template v-else>
      <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
      <UiInput v-model="email" label="E-mail" type="email" autocomplete="username" :error="state.fields.email" />
      <UiButton type="submit" :busy="state.busy">Enviar link</UiButton>
    </template>
    <RouterLink :to="{ name: 'login' }" class="py-2 text-sm font-medium text-brand underline-offset-4 hover:underline">Voltar para entrar</RouterLink>
  </form>
</template>
