<script setup lang="ts">
import { ref, watch } from 'vue'
import type { Workspace } from '../lib/api'
import { workspaceImage } from '../lib/workspaceImage'
import NameBadge from './NameBadge.vue'

/** Imagem do workspace ou, sem ela, as iniciais. */
const props = defineProps<{ workspace: Workspace }>()
const src = ref('')
watch(
  () => [props.workspace.id, props.workspace.imageId] as const,
  async ([id, imageId]) => {
    const next = imageId ? await workspaceImage(id, imageId) : ''
    if (props.workspace.id === id && props.workspace.imageId === imageId) src.value = next
  },
  { immediate: true },
)
</script>

<template>
  <img v-if="src" :src="src" alt="" class="size-11 shrink-0 rounded-xl object-contain" />
  <NameBadge v-else :name="workspace.name" square />
</template>
