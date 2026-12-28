<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { UiAlert, UiButton, UiCard, UiInput } from '@notax/ui'
import AppIcon, { type IconName } from '../../components/AppIcon.vue'
import PhotoPicker from '../../components/PhotoPicker.vue'
import WorkspaceBadge from '../../components/WorkspaceBadge.vue'
import { api, type Workspace } from '../../lib/api'
import { countNotes, countPeople } from '../../lib/labels'
import { loadWorkspaces, selectWorkspace, session } from '../../lib/session'
import { saveAll, useSave } from '../../lib/saving'
import { useAction } from '../../lib/useAction'
import { removeWorkspace } from './removeWorkspace'

const props = defineProps<{ workspaceId: string }>()
const router = useRouter()
const workspace = computed(() => session.workspaces.find((w) => w.id === props.workspaceId))
const canEdit = computed(() => ['owner', 'admin'].includes(workspace.value?.role ?? ''))
const name = ref(workspace.value?.name ?? '')
// A troca aparece em todas as telas: a lista da sessão é a única fonte.
const replace = (next: Workspace) => (session.workspaces = session.workspaces.map((w) => (w.id === next.id ? next : w)))
const image = `/workspaces/${props.workspaceId}/image`
const upload = async (file: Blob) => void replace(await api<Workspace>('PUT', image, file))
const remove = async () => void replace(await api<Workspace>('DELETE', image))
const { state, run } = useAction()
const save = () =>
  run(async () => {
    await api('PATCH', `/workspaces/${props.workspaceId}`, { name: name.value })
    await loadWorkspaces()
    name.value = workspace.value?.name ?? ''
  })
useSave({
  dirty: () => canEdit.value && !!workspace.value && name.value.trim() !== workspace.value.name,
  save,
  discard: () => (name.value = workspace.value?.name ?? ''),
})

const canDelete = computed(() => session.user?.systemRole === 'develop')
async function erase() {
  if (workspace.value && (await removeWorkspace(workspace.value))) await router.replace({ name: 'workspaces' })
}

const shortcuts: { route: string; icon: IconName; title: string; text: string }[] = [
  { route: 'documents', icon: 'receipt', title: 'Notas', text: countNotes(workspace.value?.documentCount ?? 0) },
  { route: 'periods', icon: 'calendar', title: 'Contabilidade', text: 'Meses e entregas' },
]
/** Notas e contabilidade mostram o workspace em uso: abrir por aqui também o troca. */
async function open(route: string) {
  await router.push({ name: route })
  selectWorkspace(props.workspaceId)
}
</script>

<template>
  <div class="grid grid-cols-1 gap-5">
    <div class="grid grid-cols-1 gap-3 sm:grid-cols-3">
      <button
        v-for="s in shortcuts"
        :key="s.route"
        type="button"
        class="flex items-center gap-3 rounded-2xl bg-surface p-4 text-left shadow-card transition active:scale-[.98] hover:ring-2 hover:ring-brand/40 focus-visible:outline-2 focus-visible:outline-brand"
        @click="open(s.route)"
      >
        <span class="grid size-10 shrink-0 place-items-center rounded-xl bg-brand/12 text-brand"><AppIcon :name="s.icon" /></span>
        <span class="min-w-0"><span class="block font-medium">{{ s.title }}</span><span class="block text-sm text-muted">{{ s.text }}</span></span>
      </button>
      <RouterLink
        :to="{ name: 'workspace', params: { id: workspaceId, tab: 'pessoas' } }"
        class="flex items-center gap-3 rounded-2xl bg-surface p-4 shadow-card transition active:scale-[.98] hover:ring-2 hover:ring-brand/40 focus-visible:outline-2 focus-visible:outline-brand"
      >
        <span class="grid size-10 shrink-0 place-items-center rounded-xl bg-brand/12 text-brand"><AppIcon name="users" /></span>
        <span class="min-w-0"><span class="block font-medium">Pessoas</span><span class="block text-sm text-muted">{{ countPeople(workspace?.memberCount ?? 0) }}</span></span>
      </RouterLink>
    </div>
    <UiCard v-if="canEdit && workspace" title="Identificação">
      <PhotoPicker class="mb-5" label="Logotipo do workspace" noun="logotipo" fit="contain" :present="!!workspace.imageId" :upload="upload" :remove="remove">
        <WorkspaceBadge :workspace="workspace" class="!size-24 text-3xl" />
      </PhotoPicker>
      <p class="-mt-2 mb-5 text-sm text-muted">PNG transparente aparece sem fundo.</p>
      <form class="grid gap-4" novalidate @submit.prevent="saveAll">
        <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
        <UiInput v-model="name" label="Nome do workspace" maxlength="120" autocomplete="off" :error="state.fields.name" />
        <button type="submit" class="hidden" tabindex="-1">Salvar</button>
      </form>
    </UiCard>
    <UiCard v-if="canDelete && workspace" title="Apagar workspace">
      <p class="mb-4 text-sm text-muted">Apaga as notas, os meses, os pacotes e os links do contador. As contas das pessoas continuam existindo. Não dá para desfazer.</p>
      <UiButton variant="danger" class="-ml-5" @click="erase">Apagar este workspace</UiButton>
    </UiCard>
  </div>
</template>
