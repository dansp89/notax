<script setup lang="ts">
import { computed } from 'vue'
import { UiAlert, UiButton, UiCard } from '@notax/ui'
import LoadingShimmer from '../../components/LoadingShimmer.vue'
import { describeActivity } from '../../lib/activity'
import type { AuditLog } from '../../lib/api'
import { formatDateTime } from '../../lib/labels'
import { onShown } from '../../lib/onShown'
import { session } from '../../lib/session'
import { usePagedList } from '../../lib/usePagedList'

const props = defineProps<{ workspaceId: string }>()
const { items, cursor, state, reload, more } = usePagedList<AuditLog>(() => '/audit-logs', { workspaceId: props.workspaceId })
// Notas e meses só abrem no workspace em uso.
const current = computed(() => props.workspaceId === session.workspaceId)
onShown(reload)
</script>

<template>
  <div class="grid grid-cols-1 gap-5">
    <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
    <LoadingShimmer v-if="!state.loaded && !state.error" kind="rows" :count="6" />
    <UiCard v-if="items.length">
      <ol class="-my-2 divide-y divide-line">
        <li v-for="l in items" :key="l.id" class="py-3 sm:flex sm:justify-between sm:gap-6">
          <div class="min-w-0">
            <p class="font-medium">{{ describeActivity(l.action, l.metadata).title }}</p>
            <p v-for="n in describeActivity(l.action, l.metadata).notes" :key="n" class="text-sm break-words">{{ n }}</p>
            <RouterLink
              v-if="current && l.entityType === 'fiscal_document'"
              :to="{ name: 'document', params: { id: l.entityId } }"
              class="inline-block py-1 text-sm font-medium text-brand underline-offset-4 hover:underline"
              >Ver nota</RouterLink
            >
            <RouterLink
              v-else-if="current && l.entityType === 'fiscal_period'"
              :to="{ name: 'period', params: { id: l.entityId } }"
              class="inline-block py-1 text-sm font-medium text-brand underline-offset-4 hover:underline"
              >Ver fechamento</RouterLink
            >
          </div>
          <div class="text-sm text-muted sm:shrink-0 sm:text-right">
            <p>{{ l.actorName ?? 'Usuário removido' }} · {{ formatDateTime(l.createdAt) }}</p>
            <p>{{ l.ip }}</p>
          </div>
        </li>
      </ol>
    </UiCard>
    <UiButton v-if="cursor" variant="secondary" class="justify-self-start" :busy="state.busy" @click="more">Carregar mais</UiButton>
  </div>
</template>
