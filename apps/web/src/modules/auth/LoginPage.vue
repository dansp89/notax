<script setup lang="ts">
import { reactive } from 'vue'
import { useRouter } from 'vue-router'
import { UiAlert, UiButton, UiInput } from '@notax/ui'
import { platform } from '../../lib/platform'
import { access, authenticate } from '../../lib/session'
import { useAction } from '../../lib/useAction'

const router = useRouter()
const server = platform.native && new URL(platform.native.server).host
const form = reactive({ email: '', password: '' })
const { state, run } = useAction()

const submit = () =>
  run(async () => {
    await authenticate('/auth/login', { ...form })
    await router.push({ name: 'home' })
  })
</script>

<template>
  <form class="grid gap-4" novalidate @submit.prevent="submit">
    <h1 class="text-2xl font-bold">Entrar</h1>
    <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
    <UiInput v-model="form.email" label="E-mail" type="email" autocomplete="username" :error="state.fields.email" />
    <UiInput v-model="form.password" label="Senha" type="password" autocomplete="current-password" :error="state.fields.password" />
    <UiButton type="submit" :busy="state.busy">Entrar</UiButton>
    <p v-if="access.registrationEnabled || access.passwordResetEnabled" class="flex justify-between text-sm">
      <RouterLink v-if="access.registrationEnabled" :to="{ name: 'register' }" class="py-2 font-medium text-brand underline-offset-4 hover:underline">Criar conta</RouterLink>
      <RouterLink v-if="access.passwordResetEnabled" :to="{ name: 'forgot' }" class="py-2 font-medium text-brand underline-offset-4 hover:underline">Esqueci a senha</RouterLink>
    </p>
    <RouterLink v-if="server && access.showServer" :to="{ name: 'server' }" class="rounded-xl bg-line/40 px-4 py-3 text-center text-sm text-muted">
      Servidor: <span class="font-medium break-all text-ink">{{ server }}</span>
    </RouterLink>
  </form>
</template>
