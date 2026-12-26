<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { UiAlert, UiButton, UiCard } from '@notax/ui'
import { api, type PlatformUser } from '../../lib/api'
import { formatDateTime } from '../../lib/labels'
import { useAction } from '../../lib/useAction'
import { usePagedList } from '../../lib/usePagedList'

const { items, cursor, state: list, reload, more } = usePagedList<PlatformUser>(() => '/platform/users')
const { state, run } = useAction()
const confirming = ref('')
onMounted(reload)

const change = (u: PlatformUser, action: 'suspend' | 'reactivate') =>
  run(async () => {
    const next = await api<PlatformUser>('POST', `/platform/users/${u.id}/${action}`)
    items.value = items.value.map((x) => (x.id === next.id ? next : x))
    confirming.value = ''
  })
</script>

<template>
  <UiCard title="Contas">
    <UiAlert v-if="state.error || list.error" tone="error" class="mb-4">{{ state.error || list.error }}</UiAlert>
    <ul class="-my-3 divide-y divide-line">
      <li v-for="u in items" :key="u.id" class="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 py-3">
        <div class="min-w-0">
          <p class="font-medium break-words">{{ u.name }}</p>
          <p class="text-sm break-all text-muted">{{ u.email }}</p>
          <p class="text-sm" :class="u.suspendedAt ? 'text-danger' : 'text-muted'">
            {{ u.suspendedAt ? `Suspensa em ${formatDateTime(u.suspendedAt)}` : `${u.workspaceCount} ${u.workspaceCount === 1 ? 'workspace' : 'workspaces'}${u.emailVerified ? '' : ' · e-mail não confirmado'}` }}
          </p>
        </div>
        <p v-if="u.systemRole === 'develop'" class="text-sm font-medium text-brand">develop</p>
        <UiButton v-else-if="u.suspendedAt" variant="secondary" :disabled="state.busy" :aria-label="`Reativar ${u.name}`" @click="change(u, 'reactivate')">Reativar</UiButton>
        <UiButton v-else-if="confirming !== u.id" variant="danger" :aria-label="`Suspender ${u.name}`" @click="confirming = u.id">Suspender</UiButton>
        <UiButton v-else variant="danger" :busy="state.busy" @click="change(u, 'suspend')">Confirmar</UiButton>
      </li>
    </ul>
    <UiButton v-if="cursor" variant="secondary" class="mt-4" :busy="list.busy" @click="more">Carregar mais</UiButton>
  </UiCard>
</template>
