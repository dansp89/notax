<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { UiAlert, UiButton, UiInput } from '@notax/ui'
import LoadingShimmer from '../../components/LoadingShimmer.vue'
import { api, type OpenedInvite } from '../../lib/api'
import { roleLabels } from '../../lib/labels'
import { authenticate, session } from '../../lib/session'
import { useAction } from '../../lib/useAction'
import { linkToken } from './linkToken'

const router = useRouter()
const invite = ref<OpenedInvite>()
const form = reactive({ name: '', password: '' })
const joined = ref(false)
const open = useAction()
const accept = useAction()
onMounted(() => {
  if (linkToken.value) void open.run(async () => void (invite.value = await api<OpenedInvite>('POST', '/invites/open', { token: linkToken.value })))
})

const submit = () =>
  accept.run(async () => {
    if (invite.value!.hasAccount) {
      await api('POST', '/invites/accept', { token: linkToken.value })
      session.loaded = false // a lista de workspaces mudou
      joined.value = true
      return
    }
    await authenticate('/invites/accept', { token: linkToken.value, ...form })
    await router.push({ name: 'home' })
  })
</script>

<template>
  <form class="grid gap-4" novalidate @submit.prevent="submit">
    <h1 class="text-2xl font-bold">Convite</h1>
    <UiAlert v-if="!linkToken" tone="error">Este link está incompleto. Abra o link recebido por e-mail.</UiAlert>
    <UiAlert v-else-if="open.state.error" tone="error">{{ open.state.error }}</UiAlert>
    <LoadingShimmer v-if="linkToken && !invite && !open.state.error" kind="lines" :count="2" />
    <template v-if="joined">
      <UiAlert tone="success">Pronto. O workspace já aparece na sua conta.</UiAlert>
      <RouterLink :to="{ name: 'home' }" class="py-2 text-sm font-medium text-brand underline-offset-4 hover:underline">Ir para o NotaX</RouterLink>
    </template>
    <template v-else-if="invite">
      <p class="break-words">{{ invite.invitedBy }} convidou você para <strong>{{ invite.workspaceName }}</strong>, como {{ roleLabels[invite.role].toLowerCase() }}.</p>
      <p class="text-sm text-muted">Você vai entrar com <strong class="break-all text-ink">{{ invite.email }}</strong>.</p>
      <UiAlert v-if="accept.state.error" tone="error">{{ accept.state.error }}</UiAlert>
      <template v-if="!invite.hasAccount">
        <UiInput v-model="form.name" label="Seu nome" autocomplete="name" :error="accept.state.fields.name" />
        <input type="text" name="username" autocomplete="username" :value="invite.email" class="hidden" readonly />
        <UiInput v-model="form.password" label="Crie uma senha" type="password" autocomplete="new-password" hint="Use pelo menos 10 caracteres." :error="accept.state.fields.password" />
      </template>
      <UiButton type="submit" :busy="accept.state.busy">{{ invite.hasAccount ? 'Aceitar convite' : 'Criar conta e entrar' }}</UiButton>
    </template>
  </form>
</template>
