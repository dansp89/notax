<script setup lang="ts">
import type { DocumentSummary } from '../../lib/api'
import { formatCompetence, formatDate, formatMoney, issuerLabel } from '../../lib/labels'
import StatusText from './StatusText.vue'

defineProps<{ document: DocumentSummary }>()
</script>

<template>
  <RouterLink
    :to="{ name: 'document', params: { id: document.id } }"
    class="flex min-h-16 items-center justify-between gap-4 px-4 py-3 transition active:bg-line/40 hover:bg-line/25 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-brand"
  >
    <div class="min-w-0">
      <p class="truncate font-medium">{{ issuerLabel(document) }}</p>
      <p class="text-sm text-muted">{{ document.model === '55' ? 'NF-e' : 'NFC-e' }} nº {{ document.number }} · {{ document.issueDate ? formatDate(document.issueDate) : formatCompetence(document.competence) }}</p>
    </div>
    <div class="shrink-0 text-right">
      <p class="font-medium tabular-nums">{{ document.totalAmount ? formatMoney(document.totalAmount) : 'Sem valor' }}</p>
      <StatusText :document="document" />
    </div>
  </RouterLink>
</template>
