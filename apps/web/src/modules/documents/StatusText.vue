<script setup lang="ts">
import type { DocumentSummary } from '../../lib/api'

defineProps<{ document: DocumentSummary }>()
const base = 'inline-block rounded-md px-2 py-0.5 text-xs font-medium whitespace-nowrap'
</script>

<template>
  <span class="inline-flex gap-1.5">
    <span :class="[base, document.dataSource === 'xml' ? 'bg-brand/12 text-brand' : 'bg-line/60 text-ink']">
      {{ document.dataSource === 'xml' ? 'Completa' : 'Só identificada' }}
    </span>
    <span v-if="document.processingStatus === 'reviewed'" :class="[base, 'bg-brand text-on-brand']">Revisada</span>
  </span>
</template>
