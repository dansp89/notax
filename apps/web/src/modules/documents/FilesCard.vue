<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { UiAlert, UiButton, UiCard } from '@notax/ui'
import { api, download, type DocumentFile } from '../../lib/api'
import { formatDateTime } from '../../lib/labels'
import { useAction } from '../../lib/useAction'

const props = defineProps<{ documentId: string }>()
const emit = defineEmits<{ downloaded: [] }>()
const base = `/nfce/documents/${props.documentId}/files`
const files = ref<DocumentFile[]>([])
const { state, run } = useAction()
const size = new Intl.NumberFormat('pt-BR', { maximumFractionDigits: 1 })

onMounted(() =>
  run(async () => {
    files.value = (await api<{ items: DocumentFile[] }>('GET', base)).items
  }),
)
const save = (f: DocumentFile) =>
  run(async () => {
    await download(`${base}/${f.id}`, f.name)
    emit('downloaded')
  })
</script>

<template>
  <UiCard title="Arquivos originais">
    <UiAlert v-if="state.error" tone="error" class="mb-4">{{ state.error }}</UiAlert>
    <ul class="divide-y divide-line">
      <li v-for="f in files" :key="f.id" class="flex items-center justify-between gap-4 py-3">
        <div class="min-w-0">
          <p class="truncate font-medium">{{ f.name }}</p>
          <p class="text-sm text-muted">{{ size.format(f.size / 1024) }} KB · {{ formatDateTime(f.createdAt) }}</p>
        </div>
        <UiButton variant="secondary" class="shrink-0" :disabled="state.busy" :aria-label="`Baixar ${f.name}`" @click="save(f)">Baixar</UiButton>
      </li>
    </ul>
  </UiCard>
</template>
