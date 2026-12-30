<script setup lang="ts">
import { useTemplateRef } from 'vue'
import ModalDialog from '../../components/ModalDialog.vue'
import type { DocumentDetail } from '../../lib/api'
import { formatMoney, issuerLabel } from '../../lib/labels'
import DocumentContent from './DocumentContent.vue'
import StatusText from './StatusText.vue'

/** Os dados da nota em uma janela, sem sair da aba em uso. */
defineProps<{ document: DocumentDetail }>()
const modal = useTemplateRef('modal')
defineExpose({ show: () => modal.value?.show() })
</script>

<template>
  <ModalDialog ref="modal" label="Detalhes da nota">
    <template #title>
      <h2 class="text-lg leading-tight font-bold">{{ issuerLabel(document) }}</h2>
      <p class="mt-1.5 flex flex-wrap items-center gap-2">
        <span class="font-semibold whitespace-nowrap tabular-nums">{{ document.totalAmount ? formatMoney(document.totalAmount) : 'Valor não informado' }}</span>
        <StatusText :document="document" />
      </p>
    </template>
    <DocumentContent :document="document" section="data" />
  </ModalDialog>
</template>
