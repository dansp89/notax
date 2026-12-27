<script setup lang="ts">
import { UiCard } from '@notax/ui'
import PdfOptionsForm from '../documents/PdfOptionsForm.vue'

defineProps<{ workspaceId: string }>()
</script>

<template>
  <UiCard title="PDF dos cupons"><PdfOptionsForm :workspace-id="workspaceId" /></UiCard>
</template>
