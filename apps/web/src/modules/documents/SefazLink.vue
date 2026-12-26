<script setup lang="ts">
import { ref } from 'vue'
import AppIcon from '../../components/AppIcon.vue'
import type { DocumentDetail } from '../../lib/api'
import { formatAccessKey } from '../../lib/labels'

const props = defineProps<{ document: DocumentDetail }>()
const status = ref<'copied' | 'manual'>()

/** O link abre normalmente; a cópia corre junto, no mesmo toque. */
function copy() {
  navigator.clipboard.writeText(props.document.accessKey!).then(
    () => (status.value = 'copied'),
    () => (status.value = 'manual'),
  )
}
</script>

<template>
  <div v-if="document.lookupUrl && document.accessKey" class="text-sm">
    <a v-if="document.pageUrl" :href="document.pageUrl" target="_blank" rel="noopener noreferrer" class="inline-flex items-center gap-1.5 py-1 font-medium text-brand underline">
      Abrir esta nota na SEFAZ<AppIcon name="external" class="size-4!" />
    </a>
    <a v-else :href="document.lookupUrl" target="_blank" rel="noopener noreferrer" class="inline-block py-1 font-medium text-brand underline" @click="copy">
      Copiar a chave e abrir a consulta da SEFAZ
    </a>
    <p v-if="status" role="status" class="text-muted">
      <template v-if="status === 'copied'">Chave copiada.</template>
      <template v-else>Copie a chave: <span class="break-all select-all">{{ formatAccessKey(document.accessKey) }}</span>.</template>
      No site, cole a chave e digite os 4 caracteres da imagem.
    </p>
  </div>
</template>
