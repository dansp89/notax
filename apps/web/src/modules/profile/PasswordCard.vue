<script setup lang="ts">
import { reactive, ref } from 'vue'
import { UiAlert, UiButton, UiCard, UiInput } from '@notax/ui'
import { api } from '../../lib/api'
import { session } from '../../lib/session'
import { useAction } from '../../lib/useAction'

const form = reactive({ currentPassword: '', password: '', repeat: '' })
const done = ref(false)
const mismatch = ref(false)
const { state, run } = useAction()
const submit = () => {
  done.value = false
  mismatch.value = form.password !== form.repeat
  if (mismatch.value) return
  return run(async () => {
    await api('POST', '/auth/me/password', { currentPassword: form.currentPassword, password: form.password })
    form.currentPassword = form.password = form.repeat = ''
    done.value = true
  })
}
</script>

<template>
  <UiCard title="Senha">
    <form class="grid gap-4" novalidate @submit.prevent="submit">
      <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
      <UiAlert v-if="done" tone="success">Senha alterada. As outras sessões foram encerradas.</UiAlert>
      <!-- Informa ao gerenciador de senhas de qual conta é a nova senha. -->
      <input type="text" name="username" autocomplete="username" :value="session.user?.email" class="hidden" readonly />
      <UiInput v-model="form.currentPassword" label="Senha atual" type="password" autocomplete="current-password" :error="state.fields.currentPassword" />
      <UiInput v-model="form.password" label="Nova senha" type="password" autocomplete="new-password" hint="Use pelo menos 10 caracteres." :error="state.fields.password" />
      <UiInput v-model="form.repeat" label="Repita a nova senha" type="password" autocomplete="new-password" :error="mismatch ? 'As senhas não são iguais.' : undefined" />
      <UiButton type="submit" class="justify-self-start" :busy="state.busy">Trocar senha</UiButton>
    </form>
  </UiCard>
</template>
