<script setup lang="ts">
import { onMounted } from 'vue'
import { UiAlert, UiButton, UiCard } from '@notax/ui'
import LoadingShimmer from '../../components/LoadingShimmer.vue'
import { describeActivity } from '../../lib/activity'
import type { HistoryEntry } from '../../lib/api'
import { formatDateTime } from '../../lib/labels'
import { usePagedList } from '../../lib/usePagedList'

const props = defineProps<{ documentId: string }>()
const { items, cursor, state, reload, more } = usePagedList<HistoryEntry>(() => `/nfce/documents/${props.documentId}/history?limit=20`)
onMounted(reload)
</script>

<template>
  <UiCard title="Histórico">
    <UiAlert v-if="state.error" tone="error" class="mb-4">{{ state.error }}</UiAlert>
    <LoadingShimmer v-if="!state.loaded && !state.error" kind="lines" />
    <ol class="divide-y divide-line">
      <li v-for="h in items" :key="h.id" class="py-3">
        <p class="font-medium">{{ describeActivity(h.action, h.details, h.method).title }}</p>
        <p v-for="n in describeActivity(h.action, h.details, h.method).notes" :key="n" class="text-sm break-words">{{ n }}</p>
        <p class="text-sm text-muted">{{ h.actorName ?? 'Usuário removido' }} · {{ formatDateTime(h.createdAt) }}</p>
      </li>
    </ol>
    <UiButton v-if="cursor" variant="secondary" class="mt-3" :busy="state.busy" @click="more">Carregar mais</UiButton>
  </UiCard>
</template>
