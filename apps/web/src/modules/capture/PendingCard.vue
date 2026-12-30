<script setup lang="ts">
import { UiButton, UiCard } from '@notax/ui'
import IconButton from '../../components/IconButton.vue'
import SelectBar from '../../components/SelectBar.vue'
import { discard, pending, retry, syncCaptures } from '../../lib/captures'
import { formatDateTime } from '../../lib/labels'
import type { PendingCapture } from '../../lib/platform'
import { confirmEach, useSelection } from '../../lib/selection'
import { session } from '../../lib/session'
import { useAction } from '../../lib/useAction'

const labels = { qr_code: 'QR Code', access_key: 'Chave digitada', xml: 'Arquivo da nota' }
const { state, run } = useAction()
const title = (c: PendingCapture) => c.name || labels[c.type]
const workspaceName = (id: string) => session.workspaces.find((w) => w.id === id)?.name ?? 'Workspace indisponível'

const selection = useSelection(() => pending.value.map((c) => c.id))
async function remove(ids: string[]) {
  const one = ids.length === 1
  const question = { title: one ? 'Descartar esta captura?' : `Descartar ${ids.length} capturas?`, text: `${one ? 'Ela ainda não foi enviada e sai' : 'Elas ainda não foram enviadas e saem'} do aparelho. Não dá para desfazer.`, confirm: 'Descartar', danger: true }
  if (await confirmEach(question, ids, discard)) selection.stop()
}
</script>

<template>
  <UiCard v-if="pending.length" title="No aparelho">
    <p class="text-sm text-muted">Estas capturas estão guardadas aqui e são enviadas sozinhas quando houver conexão com o aplicativo aberto.</p>
    <SelectBar v-if="pending.length > 1" v-slot="{ empty }" :selection="selection" :summary="`${pending.length} capturas`" all-label="Todas" card class="mt-2">
      <IconButton icon="trash" label="Descartar as selecionadas" tone="danger" :disabled="empty" @click="remove(selection.chosen.value)" />
    </SelectBar>
    <ul class="mt-2 divide-y divide-line">
      <li v-for="c in pending" :key="c.id">
        <component :is="selection.on.value ? 'label' : 'div'" class="flex items-center gap-3 py-3">
          <input v-if="selection.on.value" type="checkbox" class="size-5 shrink-0 accent-brand" :checked="selection.has(c.id)" @change="selection.toggle(c.id)" />
          <div class="min-w-0 flex-1">
          <p class="font-medium break-words">{{ title(c) }}</p>
          <p class="text-sm text-muted">{{ formatDateTime(c.createdAt) }} · {{ workspaceName(c.workspaceId) }}</p>
          <p class="text-sm" :class="c.error ? 'text-danger' : 'text-muted'">{{ c.error || 'Aguardando envio' }}</p>
          </div>
          <div v-if="!selection.on.value" class="-mr-2 flex shrink-0">
            <IconButton v-if="c.error" icon="refresh" label="Tentar de novo" tone="brand" :disabled="state.busy" @click="run(() => retry(c.id))" />
            <IconButton icon="trash" :label="`Descartar ${title(c)}`" tone="danger" :disabled="state.busy" @click="remove([c.id])" />
          </div>
        </component>
      </li>
    </ul>
    <UiButton variant="secondary" class="mt-3" :busy="state.busy" @click="run(syncCaptures)">Enviar agora</UiButton>
  </UiCard>
</template>
