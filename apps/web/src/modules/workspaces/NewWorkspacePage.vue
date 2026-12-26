<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { UiAlert, UiButton, UiCard, UiInput } from '@notax/ui'
import { api, type Workspace } from '../../lib/api'
import { loadWorkspaces } from '../../lib/session'
import { useAction } from '../../lib/useAction'

const router = useRouter()
const name = ref('')
const { state, run } = useAction()
const submit = () =>
  run(async () => {
    const w = await api<Workspace>('POST', '/workspaces', { name: name.value })
    await loadWorkspaces()
    await router.replace({ name: 'workspace', params: { id: w.id } })
  })
</script>

<template>
  <UiCard>
    <form class="grid gap-4" novalidate @submit.prevent="submit">
      <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
      <UiInput v-model="name" label="Nome do workspace" placeholder="Ex.: Minha empresa" maxlength="120" autocomplete="off" hint="Use um para cada empresa ou pessoa cujas notas ficam separadas." :error="state.fields.name" />
      <UiButton type="submit" class="justify-self-start" :busy="state.busy">Criar workspace</UiButton>
    </form>
  </UiCard>
</template>
