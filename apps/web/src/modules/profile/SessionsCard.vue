<script setup lang="ts">
import { ref } from 'vue'
import { UiAlert, UiButton, UiCard } from '@notax/ui'
import LoadingShimmer from '../../components/LoadingShimmer.vue'
import { api, type Session } from '../../lib/api'
import { formatDateTime } from '../../lib/labels'
import { all, live } from '../../lib/live'
import { onShown } from '../../lib/onShown'
import { useAction } from '../../lib/useAction'

const sessions = ref<Session[]>([])
const { state, run } = useAction()
const load = () => live(all<Session>('/auth/sessions'), (list) => void (sessions.value = list))
onShown(() => run(load))
const revoke = (id: string) =>
  run(async () => {
    await api('DELETE', `/auth/sessions/${id}`)
    await load()
  })
</script>

<template>
  <UiCard title="Sessões ativas">
    <UiAlert v-if="state.error" tone="error" class="mb-4">{{ state.error }}</UiAlert>
    <LoadingShimmer v-if="!sessions.length && !state.error" kind="lines" :count="3" />
    <ul class="divide-y divide-line">
      <li v-for="s in sessions" :key="s.id" class="flex items-center justify-between gap-4 py-3">
        <div class="min-w-0">
          <p class="truncate text-sm font-medium">{{ s.userAgent || 'Dispositivo não identificado' }}</p>
          <p class="text-sm text-muted">{{ s.ip }} · último uso em {{ formatDateTime(s.lastSeenAt) }}</p>
        </div>
        <span v-if="s.current" class="shrink-0 text-sm font-medium text-brand">Esta sessão</span>
        <UiButton v-else variant="danger" class="shrink-0" :disabled="state.busy" @click="revoke(s.id)">Encerrar</UiButton>
      </li>
    </ul>
  </UiCard>
</template>
