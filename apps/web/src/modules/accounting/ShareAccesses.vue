<script setup lang="ts">
import { onMounted } from 'vue'
import { UiAlert, UiButton } from '@notax/ui'
import LoadingShimmer from '../../components/LoadingShimmer.vue'
import type { ShareAccess } from '../../lib/api'
import { formatDateTime } from '../../lib/labels'
import { usePagedList } from '../../lib/usePagedList'

const props = defineProps<{ shareId: string }>()
const { items, cursor, state, reload, more } = usePagedList<ShareAccess>(() => `/shares/${props.shareId}/accesses`)
onMounted(reload)

const actions: Record<string, string> = {
  link_opened: 'Abriu o link',
  code_requested: 'Pediu um código',
  code_failed: 'Errou o código',
  access_granted: 'Entrou com o código',
  document_viewed: 'Abriu uma nota',
  file_downloaded: 'Baixou um arquivo',
  package_downloaded: 'Baixou o pacote',
  logged_out: 'Saiu',
}
</script>

<template>
  <div class="mt-3 rounded-lg bg-canvas p-3 text-sm">
    <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
    <LoadingShimmer v-if="!state.loaded && !state.error" kind="lines" :count="2" />
    <p v-if="state.loaded && !items.length" class="text-muted">O link ainda não foi aberto.</p>
    <ol class="grid gap-2">
      <li v-for="a in items" :key="a.id" class="flex flex-wrap justify-between gap-x-4">
        <span>
          {{ actions[a.action] ?? a.action }}
          <RouterLink v-if="a.details.documentId" :to="{ name: 'document', params: { id: String(a.details.documentId) } }" class="font-medium text-brand underline-offset-4 hover:underline">Ver nota</RouterLink>
        </span>
        <span class="text-muted">{{ formatDateTime(a.createdAt) }} · {{ a.ip }}</span>
      </li>
    </ol>
    <UiButton v-if="cursor" variant="secondary" class="mt-3" :busy="state.busy" @click="more">Carregar mais</UiButton>
  </div>
</template>
