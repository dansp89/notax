<script setup lang="ts">
import { ref } from 'vue'
import { UiButton, UiCard } from '@notax/ui'
import { discard, pending, retry, syncCaptures } from '../../lib/captures'
import { formatDateTime } from '../../lib/labels'
import type { PendingCapture } from '../../lib/platform'
import { session } from '../../lib/session'
import { useAction } from '../../lib/useAction'

const labels = { qr_code: 'QR Code', access_key: 'Chave digitada', xml: 'Arquivo da nota' }
const confirming = ref('')
const { state, run } = useAction()
const title = (c: PendingCapture) => c.name || labels[c.type]
const workspaceName = (id: string) => session.workspaces.find((w) => w.id === id)?.name ?? 'Workspace indisponível'

function remove(id: string) {
  if (confirming.value !== id) {
    confirming.value = id
    return
  }
  return run(() => discard(id))
}
</script>

<template>
  <UiCard v-if="pending.length" title="No aparelho">
    <p class="text-sm text-muted">Estas capturas estão guardadas aqui e são enviadas sozinhas quando houver conexão com o aplicativo aberto.</p>
    <ul class="mt-2 divide-y divide-line">
      <li v-for="c in pending" :key="c.id" class="py-3">
        <p class="font-medium break-words">{{ title(c) }}</p>
        <p class="text-sm text-muted">{{ formatDateTime(c.createdAt) }} · {{ workspaceName(c.workspaceId) }}</p>
        <p class="text-sm" :class="c.error ? 'text-danger' : 'text-muted'">{{ c.error || 'Aguardando envio' }}</p>
        <div class="mt-1 flex flex-wrap gap-2">
          <UiButton v-if="c.error" variant="secondary" :disabled="state.busy" @click="run(() => retry(c.id))">Tentar de novo</UiButton>
          <UiButton variant="danger" :disabled="state.busy" :aria-label="`Descartar ${title(c)}`" @click="remove(c.id)">
            {{ confirming === c.id ? 'Confirmar descarte' : 'Descartar' }}
          </UiButton>
        </div>
      </li>
    </ul>
    <UiButton variant="secondary" class="mt-3" :busy="state.busy" @click="run(syncCaptures)">Enviar agora</UiButton>
  </UiCard>
</template>
