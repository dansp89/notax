<script setup lang="ts">
import { reactive, ref } from 'vue'
import { UiAlert, UiButton, UiCard, UiInput } from '@notax/ui'
import { api } from '../../lib/api'
import { session } from '../../lib/session'
import { useAction } from '../../lib/useAction'

const form = reactive({ email: '', password: '' })
const sentTo = ref('')
const { state, run } = useAction()
const submit = () => {
  sentTo.value = ''
  return run(async () => {
    await api('POST', '/auth/me/email', { ...form })
    sentTo.value = form.email.trim()
    form.email = form.password = ''
  })
}
</script>

<template>
  <UiCard title="E-mail">
    <p class="mb-4 text-sm text-muted">Você entra com <strong class="break-all text-ink">{{ session.user?.email }}</strong>.</p>
    <form class="grid gap-4" novalidate @submit.prevent="submit">
      <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
      <UiAlert v-if="sentTo" tone="success">
        Enviamos um link para <strong class="break-all">{{ sentTo }}</strong>. O e-mail da conta só muda depois que você abrir esse link.
      </UiAlert>
      <UiInput v-model="form.email" label="Novo e-mail" type="email" autocomplete="email" :error="state.fields.email" />
      <UiInput v-model="form.password" label="Sua senha" type="password" autocomplete="current-password" :error="state.fields.password" />
      <UiButton type="submit" class="justify-self-start" :busy="state.busy">Trocar e-mail</UiButton>
    </form>
  </UiCard>
</template>
