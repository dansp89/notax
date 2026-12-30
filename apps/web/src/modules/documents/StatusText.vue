<script setup lang="ts">
import type { DocumentSummary } from '../../lib/api'

defineProps<{ document: DocumentSummary }>()
const labels = { xml: 'Completa', sefaz: 'Dados da SEFAZ', qr_code: 'Só identificada', access_key: 'Só identificada' }
const base = 'inline-block rounded-md px-2 py-0.5 text-xs font-medium whitespace-nowrap'
</script>

<template>
  <span class="inline-flex gap-1.5">
    <span :class="[base, ['xml', 'sefaz'].includes(document.dataSource) ? 'bg-success/12 text-success' : 'bg-warning/12 text-warning']">
      {{ labels[document.dataSource] }}
    </span>
    <span v-if="document.fiscalStatus === 'cancelled'" :class="[base, 'bg-danger/10 text-danger']">Cancelada</span>
    <span v-if="document.processingStatus === 'reviewed'" :class="[base, 'bg-brand text-on-brand']">Revisada</span>
  </span>
</template>
