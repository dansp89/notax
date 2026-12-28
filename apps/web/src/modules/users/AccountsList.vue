<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { UiAlert, UiButton, UiInput } from '@notax/ui'
import LoadingShimmer from '../../components/LoadingShimmer.vue'
import AppIcon from '../../components/AppIcon.vue'
import ListGroup from '../../components/ListGroup.vue'
import NameBadge from '../../components/NameBadge.vue'
import StatusPill from '../../components/StatusPill.vue'
import type { PlatformUser } from '../../lib/api'
import { systemRoleLabels } from '../../lib/labels'
import { usePagedList } from '../../lib/usePagedList'
import { userStatus } from './userStatus'

const filters = [
  { id: '', label: 'Todas' },
  { id: 'active', label: 'Ativas' },
  { id: 'pending', label: 'Aguardando acesso' },
  { id: 'suspended', label: 'Suspensas' },
]
const search = ref('')
const status = ref('')
const { items, cursor, state, reload, more } = usePagedList<PlatformUser>(() => {
  const query = new URLSearchParams({ ...(search.value.trim() && { q: search.value.trim() }), ...(status.value && { status: status.value }) }).toString()
  return `/platform/users${query && `?${query}`}`
})
onMounted(reload)
watch(status, reload)
let timer: ReturnType<typeof setTimeout> | undefined
watch(search, () => {
  clearTimeout(timer)
  timer = setTimeout(reload, 300)
})
onBeforeUnmount(() => clearTimeout(timer))
const count = (n: number) => (n === 1 ? '1 workspace' : `${n} workspaces`)
</script>

<template>
  <div class="grid grid-cols-1 gap-4">
    <UiInput v-model="search" label="Buscar por nome ou e-mail" type="search" autocomplete="off" />
    <div role="group" aria-label="Situação" class="flex flex-wrap gap-2">
      <button
        v-for="f in filters"
        :key="f.id"
        type="button"
        :aria-pressed="status === f.id"
        class="min-h-10 rounded-full border border-line px-4 text-sm font-medium text-muted transition active:scale-[.97] hover:text-ink focus-visible:outline-2 focus-visible:outline-brand aria-pressed:border-brand aria-pressed:bg-brand/12 aria-pressed:text-brand"
        @click="status = f.id"
      >
        {{ f.label }}
      </button>
    </div>
    <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
    <LoadingShimmer v-if="!state.loaded && !state.error" kind="rows" :count="6" />
    <UiAlert v-else-if="state.loaded && !items.length">Nenhuma conta encontrada.</UiAlert>
    <ListGroup v-if="items.length" tag="ul" :aria-busy="state.busy">
      <li v-for="u in items" :key="u.id">
        <RouterLink
          :to="{ name: 'user', params: { id: u.id } }"
          class="flex min-h-18 items-center gap-3 px-4 py-3 transition active:bg-line/40 hover:bg-line/25 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-brand"
        >
          <NameBadge :name="u.name" />
          <span class="min-w-0 flex-1">
            <span class="block truncate font-medium">{{ u.name }}</span>
            <span class="block truncate text-sm text-muted">{{ u.email }}</span>
          </span>
          <span class="flex shrink-0 flex-col items-end gap-1">
            <StatusPill v-if="u.systemRole && !u.suspendedAt" tone="brand">{{ systemRoleLabels[u.systemRole] }}</StatusPill>
            <StatusPill v-else :tone="userStatus(u).tone">{{ userStatus(u).label }}</StatusPill>
            <span class="hidden text-sm text-muted sm:block">{{ count(u.workspaceCount) }}</span>
          </span>
          <AppIcon name="next" class="!size-5 text-muted" />
        </RouterLink>
      </li>
    </ListGroup>
    <UiButton v-if="cursor" variant="secondary" class="justify-self-start" :busy="state.busy" @click="more">Carregar mais</UiButton>
  </div>
</template>
