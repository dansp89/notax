<script setup lang="ts">
import { reactive } from 'vue'
import { useRouter } from 'vue-router'
import { UiAlert, UiButton, UiInput } from '@notax/ui'
import { authenticate } from '../../lib/session'
import { useAction } from '../../lib/useAction'

const router = useRouter()
const form = reactive({ setupCode: '', name: '', email: '', password: '' })
const { state, run } = useAction()

const submit = () =>
  run(async () => {
    await authenticate('/setup', { ...form })
    await router.push({ name: 'home' })
  })
</script>

<template>
  <form class="grid gap-4" novalidate @submit.prevent="submit">
    <div>
      <h1 class="text-2xl font-bold">Instalar o NotaX</h1>
      <p class="mt-1 text-sm text-muted">Crie a primeira conta, com o papel develop. Esta página deixa de funcionar depois disso.</p>
    </div>
    <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
    <div>
      <UiInput v-model="form.setupCode" label="Código de instalação" autocomplete="off" autocapitalize="characters" spellcheck="false" :error="state.fields.setupCode" />
      <p class="mt-1.5 text-sm text-muted">Para vê-lo, execute no servidor, em deployments/docker:</p>
      <code class="mt-1 block rounded-lg bg-line/50 px-3 py-2 text-xs break-words select-all">docker compose exec api /server setup-code</code>
    </div>
    <UiInput v-model="form.name" label="Nome" autocomplete="name" :error="state.fields.name" />
    <UiInput v-model="form.email" label="E-mail" type="email" autocomplete="username" :error="state.fields.email" />
    <UiInput v-model="form.password" label="Senha" type="password" autocomplete="new-password" hint="Use pelo menos 10 caracteres." :error="state.fields.password" />
    <UiButton type="submit" :busy="state.busy">Criar conta develop</UiButton>
  </form>
</template>
