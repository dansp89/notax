<script setup lang="ts">
import { ref } from 'vue'
import { UiAlert, UiButton, UiInput } from '@notax/ui'
import { api, ApiError } from '../../lib/api'
import { session } from '../../lib/session'
import { useAction } from '../../lib/useAction'
import { linkToken } from './linkToken'

/** "change" confirma a troca de e-mail pedida no perfil. */
const props = defineProps<{ change?: boolean }>()
const done = ref(false)
const { state, run } = useAction()
const askPassword = ref(false)
const password = ref('')

// Exige um clique para que leitores automáticos de e-mail não consumam o link.
const confirm = () =>
  run(async () => {
    if (props.change) await api('POST', '/auth/email-change/confirm', { token: linkToken.value })
    else {
      try {
        await api('POST', '/auth/email-verification/confirm', { token: linkToken.value, ...(password.value && { password: password.value }) })
      } catch (e) {
        // Sem ter entrado na conta, é preciso provar que ela é sua.
        if (!(e instanceof ApiError) || e.code !== 'PASSWORD_REQUIRED') throw e
        askPassword.value = true
        return
      }
    }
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
      <form class="grid gap-4" novalidate @submit.prevent="confirm">
        <template v-if="askPassword">
          <UiInput v-model="password" label="Senha da conta" type="password" autocomplete="current-password" :error="state.fields.password" />
          <p class="text-sm text-muted">
            Não foi você quem criou esta conta?
            <RouterLink :to="{ name: 'forgot' }" class="font-medium text-brand underline-offset-4 hover:underline">Defina uma nova senha</RouterLink>
            para assumi-la.
          </p>
        </template>
        <UiButton type="submit" :busy="state.busy">{{ change ? 'Usar este e-mail' : 'Confirmar meu e-mail' }}</UiButton>
      </form>
    </template>
    <UiAlert v-else tone="error">Este link está incompleto. Abra o link recebido por e-mail.</UiAlert>
    <RouterLink :to="{ name: 'home' }" class="py-2 text-sm font-medium text-brand underline-offset-4 hover:underline">Ir para o NotaX</RouterLink>
  </div>
</template>
