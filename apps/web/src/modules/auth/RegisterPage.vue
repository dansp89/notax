<script setup lang="ts">
import { reactive } from 'vue'
import { useRouter } from 'vue-router'
import { UiAlert, UiButton, UiInput } from '@notax/ui'
import { authenticate } from '../../lib/session'
import { useAction } from '../../lib/useAction'

const router = useRouter()
const form = reactive({ name: '', email: '', password: '' })
const { state, run } = useAction()

const submit = () =>
  run(async () => {
    await authenticate('/auth/register', { ...form })
    await router.push({ name: 'home' })
  })
</script>

<template>
  <form class="grid gap-4" novalidate @submit.prevent="submit">
    <h1 class="text-2xl font-bold">Criar conta</h1>
    <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
    <UiInput v-model="form.name" label="Nome" autocomplete="name" :error="state.fields.name" />
    <UiInput v-model="form.email" label="E-mail" type="email" autocomplete="username" :error="state.fields.email" />
    <UiInput
      v-model="form.password"
      label="Senha"
      type="password"
      autocomplete="new-password"
      hint="Use pelo menos 10 caracteres."
      :error="state.fields.password"
    />
    <UiButton type="submit" :busy="state.busy">Criar conta</UiButton>
    <RouterLink :to="{ name: 'login' }" class="py-2 text-sm font-medium text-brand underline-offset-4 hover:underline">Já tenho conta</RouterLink>
  </form>
</template>
