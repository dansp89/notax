<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { UiAlert, UiButton, UiCard, UiCombobox, UiInput } from '@notax/ui'
import { api, listAll, type Member, type Workspace } from '../../lib/api'
import { roleLabels, roleOptions } from '../../lib/labels'
import { loadWorkspaces, session } from '../../lib/session'
import { useAction } from '../../lib/useAction'

const props = defineProps<{ workspace: Workspace }>()
const base = `/workspaces/${props.workspace.id}/members`
const members = ref<Member[]>([])
const form = reactive({ email: '', role: 'member' })
const list = useAction()
const add = useAction()

const isOwner = computed(() => props.workspace.role === 'owner')
const canManage = computed(() => isOwner.value || props.workspace.role === 'admin')
const roles = computed(() => roleOptions.filter((r) => isOwner.value || r.value !== 'owner'))
const editable = (m: Member) => canManage.value && (isOwner.value || m.role !== 'owner')
const isMe = (m: Member) => m.userId === session.user?.id

const load = async () => {
  members.value = await listAll<Member>(base)
}
onMounted(() => list.run(load))

const submit = () =>
  add.run(async () => {
    await api('POST', base, { ...form })
    form.email = ''
    await load()
  })
const changeRole = (m: Member, role: string) =>
  list.run(async () => {
    await api('PATCH', `${base}/${m.id}`, { role })
    if (isMe(m)) await loadWorkspaces()
    await load()
  })
function remove(m: Member) {
  const question = isMe(m) ? 'Sair deste workspace?' : `Remover ${m.name} do workspace?`
  if (!confirm(question)) return
  return list.run(async () => {
    await api('DELETE', `${base}/${m.id}`)
    if (isMe(m)) await loadWorkspaces()
    else await load()
  })
}
</script>

<template>
  <UiCard title="Membros">
    <UiAlert v-if="list.state.error" tone="error" class="mb-4">{{ list.state.error }}</UiAlert>
    <ul class="divide-y divide-line">
      <li v-for="m in members" :key="m.id" class="grid grid-cols-1 gap-3 py-3 sm:grid-cols-[minmax(0,1fr)_11rem_auto] sm:items-center">
        <div class="min-w-0">
          <p class="truncate font-medium">{{ m.name }}<span v-if="isMe(m)" class="text-muted"> (você)</span></p>
          <p class="truncate text-sm text-muted">{{ m.email }}</p>
        </div>
        <UiCombobox
          v-if="editable(m)"
          :model-value="m.role"
          :label="`Papel de ${m.name}`"
          hide-label
          :options="roles"
          :disabled="list.state.busy"
          @update:model-value="changeRole(m, $event)"
        />
        <p v-else class="text-sm">{{ roleLabels[m.role] }}</p>
        <UiButton v-if="editable(m) || isMe(m)" variant="danger" class="justify-self-start" :disabled="list.state.busy" @click="remove(m)">
          {{ isMe(m) ? 'Sair' : 'Remover' }}
        </UiButton>
      </li>
    </ul>
    <form v-if="canManage" class="mt-5 grid gap-3 border-t border-line pt-5" novalidate @submit.prevent="submit">
      <UiAlert v-if="add.state.error" tone="error">{{ add.state.error }}</UiAlert>
      <UiInput
        v-model="form.email"
        label="Adicionar por e-mail"
        type="email"
        autocomplete="off"
        hint="A pessoa precisa ter uma conta com e-mail confirmado."
        :error="add.state.fields.email"
      />
      <UiCombobox v-model="form.role" label="Papel" :options="roles" />
      <UiButton type="submit" class="justify-self-start" :busy="add.state.busy">Adicionar membro</UiButton>
    </form>
  </UiCard>
</template>
