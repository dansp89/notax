<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { UiAlert, UiButton, UiInput } from '@notax/ui'
import { platform } from '../../lib/platform'
import { changeServer } from '../../lib/session'
import { useAction } from '../../lib/useAction'

const router = useRouter()
const current = platform.native?.server ?? ''
const address = ref(current)
const { state, run } = useAction()

const submit = () =>
  run(async () => {
    await changeServer(address.value)
    await router.push({ name: 'login' })
  })
</script>

<template>
  <form class="grid gap-4" novalidate @submit.prevent="submit">
    <div>
      <h1 class="text-2xl font-bold">Conectar ao servidor</h1>
      <p class="mt-1 text-sm text-muted">Informe o endereço do NotaX que você ou sua empresa usa.</p>
    </div>
    <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
    <UiInput
      v-model="address"
      label="Endereço"
      type="url"
      inputmode="url"
      autocapitalize="none"
      autocomplete="url"
      spellcheck="false"
      placeholder="notas.suaempresa.com.br"
    />
    <UiButton type="submit" :busy="state.busy" :disabled="!address.trim()">{{ state.busy ? 'Conectando…' : 'Conectar' }}</UiButton>
    <RouterLink v-if="current" :to="{ name: 'login' }" class="py-2 text-sm font-medium text-brand underline-offset-4 hover:underline">Cancelar</RouterLink>
  </form>
</template>
