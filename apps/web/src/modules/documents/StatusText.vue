<script setup lang="ts">
import { computed } from 'vue'
import type { DocumentSummary } from '../../lib/api'

const props = defineProps<{ document: DocumentSummary }>()
const complete = computed(() => props.document.dataSource === 'xml')
</script>

<template>
  <span
    class="inline-block rounded-md px-2 py-0.5 text-xs font-medium whitespace-nowrap"
    :class="complete ? 'bg-brand/12 text-brand' : 'bg-line/60 text-ink'"
  >
    {{ complete ? 'Completa' : 'Só identificada' }}
  </span>
</template>
