<script setup lang="ts">
import { computed, ref } from 'vue'
import { UiAlert, UiButton, UiCard, UiInput } from '@notax/ui'
import { api, type Workspace } from '../../lib/api'
import { loadWorkspaces, selectWorkspace, session, workspace } from '../../lib/session'
import { useAction } from '../../lib/useAction'

const name = ref(workspace.value?.name ?? '')
const newName = ref('')
const canEdit = computed(() => workspace.value && ['owner', 'admin'].includes(workspace.value.role))
const rename = useAction()
const create = useAction()

const submitRename = () =>
  rename.run(async () => {
    await api('PATCH', `/workspaces/${workspace.value!.id}`, { name: name.value })
    await loadWorkspaces()
  })
const submitCreate = () =>
  create.run(async () => {
    const created = await api<Workspace>('POST', '/workspaces', { name: newName.value })
    session.workspaces.push(created)
    selectWorkspace(created.id)
  })
</script>

<template>
  <UiCard title="Workspace">
    <div class="grid grid-cols-1 gap-5">
      <form v-if="canEdit" class="grid gap-3" novalidate @submit.prevent="submitRename">
        <UiAlert v-if="rename.state.error" tone="error">{{ rename.state.error }}</UiAlert>
        <UiInput v-model="name" label="Nome do workspace atual" :error="rename.state.fields.name" />
        <UiButton type="submit" class="justify-self-start" :busy="rename.state.busy" :disabled="name === workspace?.name">Salvar nome</UiButton>
      </form>
      <form class="grid gap-3" novalidate @submit.prevent="submitCreate">
        <UiAlert v-if="create.state.error" tone="error">{{ create.state.error }}</UiAlert>
        <UiInput v-model="newName" label="Novo workspace" placeholder="Ex.: Minha empresa" :error="create.state.fields.name" />
        <UiButton type="submit" variant="secondary" class="justify-self-start" :busy="create.state.busy">Criar workspace</UiButton>
      </form>
    </div>
  </UiCard>
</template>
