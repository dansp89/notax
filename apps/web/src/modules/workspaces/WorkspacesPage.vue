<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { UiAlert, UiInput } from '@notax/ui'
import WorkspaceBadge from '../../components/WorkspaceBadge.vue'
import PageIntro from '../../components/PageIntro.vue'
import StatusPill from '../../components/StatusPill.vue'
import { countNotes, countPeople, roleLabels } from '../../lib/labels'
import { loadWorkspaces, session } from '../../lib/session'
import { useAction } from '../../lib/useAction'
import IconButton from '../../components/IconButton.vue'
import SelectBar from '../../components/SelectBar.vue'
import { useSelection } from '../../lib/selection'
import { removeWorkspace, removeWorkspaces } from './removeWorkspace'

const { state, run } = useAction()
onMounted(() => run(loadWorkspaces)) // atualiza as quantidades
const canDelete = computed(() => session.user?.systemRole === 'develop')
const search = ref('')
const normalize = (s: string) => s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase()
const shown = computed(() => session.workspaces.filter((w) => normalize(w.name).includes(normalize(search.value.trim()))))
const selection = useSelection(() => shown.value.map((w) => w.id))
async function removeMany() {
  if (await removeWorkspaces(shown.value.filter((w) => selection.has(w.id)))) selection.stop()
}
</script>

<template>
  <div class="grid grid-cols-1 gap-5">
    <PageIntro text="Cada workspace tem notas, pessoas e contabilidade próprias. Nada passa de um para o outro." :to="{ name: 'workspace-new' }" action="Novo workspace" />
    <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
    <UiInput v-if="session.workspaces.length > 6" v-model="search" label="Buscar workspace" type="search" autocomplete="off" />
    <UiAlert v-if="!shown.length">{{ search.trim() ? 'Nenhum workspace com este nome.' : 'Você ainda não participa de nenhum workspace.' }}</UiAlert>
    <SelectBar v-if="canDelete && shown.length > 1" v-slot="{ empty }" :selection="selection" :all-label="search.trim() ? 'Todos desta busca' : 'Todos os workspaces'" :summary="`${shown.length} workspaces`" class="-my-2">
      <IconButton icon="trash" label="Apagar os selecionados" tone="danger" :disabled="empty" @click="removeMany" />
    </SelectBar>
    <ul class="grid grid-cols-1 gap-4 sm:grid-cols-2">
      <li v-for="w in shown" :key="w.id" class="relative">
        <label v-if="selection.on.value" class="absolute inset-0 z-10 flex cursor-pointer items-end justify-end rounded-2xl p-5" :class="selection.has(w.id) && 'ring-2 ring-brand'">
          <input type="checkbox" class="size-5 accent-brand" :aria-label="w.name" :checked="selection.has(w.id)" @change="selection.toggle(w.id)" />
        </label>
        <RouterLink
          :inert="selection.on.value"
          :to="{ name: 'workspace', params: { id: w.id } }"
          class="flex h-full flex-col gap-4 rounded-2xl bg-surface p-5 shadow-card transition active:scale-[.98] hover:ring-2 hover:ring-brand/40 focus-visible:outline-2 focus-visible:outline-brand"
        >
          <span class="flex items-center gap-3">
            <WorkspaceBadge :workspace="w" />
            <span class="min-w-0 flex-1">
              <span class="line-clamp-2 font-semibold break-words">{{ w.name }}</span>
              <span class="block text-sm text-muted">{{ roleLabels[w.role] }}</span>
            </span>
            <StatusPill v-if="w.id === session.workspaceId" tone="brand">Em uso</StatusPill>
          </span>
          <span class="mt-auto flex gap-4 border-t border-line pt-3 text-sm text-muted">
            <span>{{ countNotes(w.documentCount) }}</span><span>{{ countPeople(w.memberCount) }}</span>
          </span>
        </RouterLink>
        <IconButton v-if="canDelete && !selection.on.value" icon="trash" :label="`Apagar ${w.name}`" tone="danger" class="!absolute right-2 bottom-1.5" @click="removeWorkspace(w)" />
      </li>
    </ul>
  </div>
</template>
