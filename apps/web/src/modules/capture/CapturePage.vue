<script setup lang="ts">
import { computed, ref, useTemplateRef } from 'vue'
import { UiAlert, UiButton, UiCard, UiInput } from '@notax/ui'
import { api, type CaptureResult, type DocumentSummary, type ImportResult } from '../../lib/api'
import { formatMoney, issuerLabel } from '../../lib/labels'
import { workspace } from '../../lib/session'
import { useAction } from '../../lib/useAction'
import { chunkFiles, isTooLarge } from './chunkFiles'
import QrScanner from './QrScanner.vue'

type Method = 'qr' | 'key' | 'xml'
interface Entry {
  id: number
  title: string
  message: string
  failed: boolean
  document?: DocumentSummary
}

const methods: { id: Method; label: string }[] = [
  { id: 'qr', label: 'QR Code' },
  { id: 'key', label: 'Chave' },
  { id: 'xml', label: 'XML' },
]
const messages = { created: 'Nota capturada.', completed: 'Nota já conhecida, agora com mais dados.', duplicate: 'Esta nota já estava salva.' }

const method = ref<Method>('qr')
const key = ref('')
const entries = ref<Entry[]>([])
const files = useTemplateRef('files')
const { state, run } = useAction()
const canCapture = computed(() => workspace.value && workspace.value.role !== 'viewer')
let next = 0

function add(entry: Omit<Entry, 'id'>) {
  entries.value.unshift({ id: next++, ...entry })
}

function show(result: CaptureResult) {
  add({ title: issuerLabel(result.document), message: messages[result.outcome], failed: false, document: result.document })
}

function capture(type: 'qr_code' | 'access_key', value: string) {
  return run(async () => {
    show(await api<CaptureResult>('POST', '/nfce/captures', { type, value }))
    key.value = ''
  })
}

function importFiles(event: Event) {
  const input = event.target as HTMLInputElement
  const selected = [...(input.files ?? [])]
  input.value = ''
  if (!selected.length) return
  return run(async () => {
    // Arquivos grandes demais não são enviados: poderiam fazer o envio inteiro ser recusado.
    for (const f of selected.filter(isTooLarge)) add({ title: f.name, message: 'O arquivo passa de 2 MB.', failed: true })
    for (const group of chunkFiles(selected.filter((f) => !isTooLarge(f)))) {
      const form = new FormData()
      for (const f of group) form.append('files', f, f.name)
      const { results } = await api<{ results: ImportResult[] }>('POST', '/nfce/import/xml', form)
      for (const r of results) {
        if (r.document && r.outcome) show({ outcome: r.outcome, document: r.document })
        else add({ title: r.fileName, message: r.error?.message ?? 'Não foi possível importar.', failed: true })
      }
    }
  })
}
</script>

<template>
  <div class="grid grid-cols-1 gap-5">
    <h1 class="text-2xl font-bold">Capturar nota</h1>
    <UiAlert v-if="!canCapture">Seu papel neste workspace permite apenas consultar notas.</UiAlert>
    <template v-else>
      <p class="text-sm text-muted">Por enquanto, somente NFC-e emitidas no Amazonas.</p>
      <div class="flex gap-1 rounded-xl border border-line bg-surface p-1" role="group" aria-label="Forma de captura">
        <button
          v-for="m in methods"
          :key="m.id"
          type="button"
          :aria-pressed="method === m.id"
          class="min-h-11 flex-1 rounded-lg text-sm font-semibold focus-visible:outline-2 focus-visible:outline-brand"
          :class="method === m.id ? 'bg-brand text-on-brand' : 'text-muted hover:text-ink'"
          @click="method = m.id"
        >
          {{ m.label }}
        </button>
      </div>
      <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
      <UiCard>
        <QrScanner v-if="method === 'qr'" :busy="state.busy" @read="capture('qr_code', $event)" />
        <form v-else-if="method === 'key'" class="grid grid-cols-1 gap-4" novalidate @submit.prevent="capture('access_key', key)">
          <UiInput
            v-model="key"
            label="Chave de acesso"
            autocomplete="off"
            autocapitalize="characters"
            spellcheck="false"
            maxlength="60"
            hint="Os 44 caracteres impressos perto do QR Code."
          />
          <UiButton type="submit" class="justify-self-start" :busy="state.busy" :disabled="!key.trim()">Capturar</UiButton>
        </form>
        <div v-else class="grid grid-cols-1 gap-4">
          <p class="text-sm text-muted">O XML traz a nota completa: itens, tributos e pagamentos. Peça o arquivo ao estabelecimento.</p>
          <UiButton class="justify-self-start" :busy="state.busy" @click="files?.click()">
            {{ state.busy ? 'Importando…' : 'Escolher arquivos XML' }}
          </UiButton>
          <input ref="files" type="file" accept=".xml,text/xml,application/xml" multiple class="hidden" aria-label="Arquivos XML" @change="importFiles" />
        </div>
      </UiCard>
      <UiCard v-if="entries.length" title="Capturas desta visita">
        <ul class="divide-y divide-line" aria-live="polite">
          <li v-for="e in entries" :key="e.id" class="flex items-center justify-between gap-4 py-3">
            <div class="min-w-0">
              <p class="truncate font-medium">{{ e.title }}</p>
              <p class="text-sm" :class="e.failed ? 'text-danger' : 'text-muted'">
                {{ e.message }}{{ e.document?.totalAmount ? ` ${formatMoney(e.document.totalAmount)}` : '' }}
              </p>
            </div>
            <RouterLink
              v-if="e.document"
              :to="{ name: 'document', params: { id: e.document.id } }"
              class="shrink-0 py-2 text-sm font-medium text-brand underline-offset-4 hover:underline"
            >
              Ver nota
            </RouterLink>
          </li>
        </ul>
      </UiCard>
    </template>
  </div>
</template>
