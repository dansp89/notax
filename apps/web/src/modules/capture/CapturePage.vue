<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { UiAlert, UiButton, UiCard, UiInput } from '@notax/ui'
import { api, ApiError, type CaptureResult, type DocumentDetail, type DocumentSummary, type ImportResult } from '../../lib/api'
import { toBase64 } from '../../lib/base64'
import * as captures from '../../lib/captures'
import { formatMoney, issuerLabel } from '../../lib/labels'
import { followLookup } from '../../lib/lookup'
import { platform } from '../../lib/platform'
import { workspace } from '../../lib/session'
import { useAction } from '../../lib/useAction'
import SefazLink from '../documents/SefazLink.vue'
import { chunkFiles, isTooLarge } from './chunkFiles'
import { decodePhoto } from './decodeQr'
import DropZone from './DropZone.vue'
import { loadPhoto, PHOTO_TYPES } from './loadPhoto'
import PendingCard from './PendingCard.vue'
import QrScanner from './QrScanner.vue'

type Method = 'qr' | 'key'
interface Entry {
  id: number
  title: string
  message: string
  failed: boolean
  document?: DocumentSummary
  /** Preenchido enquanto a nota ainda não tem os itens. */
  detail?: DocumentDetail
}

const methods: { id: Method; label: string }[] = [
  { id: 'qr', label: 'QR Code' },
  { id: 'key', label: 'Chave' },
]
const messages = { created: 'Nota capturada.', completed: 'Nota já conhecida, agora com mais dados.', duplicate: 'Esta nota já estava salva.' }

const method = ref<Method>('qr')
const key = ref('')
const captcha = ref('')
const challenge = ref<{ sessionId: string; image: string; mediaType: string } | null>(null)
const entries = ref<Entry[]>([])
/** As falhas primeiro: em um lote grande, são elas que pedem atenção. */
const listed = computed(() => [...entries.value].sort((a, b) => Number(b.failed) - Number(a.failed)))
const progress = ref('')
const batch = ref<{ read: number; failed: number }>()
const { state, run } = useAction()
const canCapture = computed(() => workspace.value && workspace.value.role !== 'viewer')
let next = 0
const lookupMessages = { pending: 'Buscando os dados na SEFAZ…', done: 'Dados recebidos da SEFAZ.', failed: 'A SEFAZ não devolveu os dados.' }
const gone = new AbortController()
onBeforeUnmount(() => gone.abort())

function add(entry: Omit<Entry, 'id'>) {
  entries.value.unshift({ id: next++, ...entry })
  return entries.value[0]!
}

function show(result: CaptureResult) {
  const entry = add({ title: issuerLabel(result.document), message: messages[result.outcome], failed: false, document: result.document })
  if (['xml', 'sefaz'].includes(result.document.dataSource)) return
  const known = entry.message
  void followLookup(
    result.document.id,
    (detail) => {
      entry.detail = detail
      entry.document = detail
      entry.title = issuerLabel(detail)
      entry.message = detail.lookup ? `${known} ${lookupMessages[detail.lookup.status]}` : known
    },
    gone.signal,
  )
}

// No aplicativo, a nota pode ser aceita agora ou só quando a conexão voltar.
if (platform.native) onBeforeUnmount(captures.onSent(show))

async function submit(type: 'qr_code' | 'access_key', value: string) {
  if (platform.native) await captures.capture(type, value)
  else show(await api<CaptureResult>('POST', '/nfce/captures', { type, value }))
}

function capture(type: 'qr_code' | 'access_key', value: string) {
  return run(async () => {
    await submit(type, value)
    if (key.value === value) key.value = '' // preserva o que foi digitado durante a espera
  })
}

async function loadChallenge() {
  challenge.value = null
  captcha.value = ''
  challenge.value = await api<{ sessionId: string; image: string; mediaType: string }>('POST', '/nfce/sefaz/consultations/challenge')
}
const startSefazConsultation = () => run(loadChallenge)

function submitSefazConsultation() {
  const sessionId = challenge.value?.sessionId
  if (!sessionId || captcha.value.trim().length !== 4) return
  return run(async () => {
    const accessKey = key.value.trim()
    try {
      show(await api<CaptureResult>('POST', '/nfce/sefaz/consultations', { sessionId, accessKey, captcha: captcha.value.trim() }))
    } catch (e) {
      // Cada imagem vale para um envio: a próxima já aparece, junto com o motivo da recusa.
      await loadChallenge().catch(() => {})
      throw e
    }
    challenge.value = null
    captcha.value = ''
    if (key.value.trim() === accessKey) key.value = ''
  })
}

const isXml = (f: File) => /\.xml$/i.test(f.name) || /^(text|application)\/xml$/.test(f.type)

/** Um arquivo XML solto na página ainda é aceito, embora a tela só peça fotos. */
function receive(selected: File[]) {
  return run(async () => {
    const xml = selected.filter(isXml), photos = selected.filter((f) => !isXml(f))
    let read = 0
    batch.value = undefined
    try {
      for (const [i, f] of photos.entries()) {
        if (gone.signal.aborted) return
        progress.value = photos.length > 1 ? `Lendo foto ${i + 1} de ${photos.length}…` : 'Lendo a foto…'
        if (await importPhoto(f)) read++
      }
      if (photos.length > 1) batch.value = { read, failed: photos.length - read }
      progress.value = 'Importando…'
      if (xml.length) await importXml(xml)
    } finally {
      progress.value = ''
    }
  })
}

/** Devolve true quando a nota foi capturada. */
async function importPhoto(file: File): Promise<boolean> {
  const failed = (message: string) => {
    add({ title: file.name || 'Foto', message, failed: true })
    return false
  }
  await new Promise((r) => setTimeout(r, 30)) // deixa a tela mostrar o andamento
  let value: string | null
  try {
    const photo = await loadPhoto(file)
    value = await decodePhoto(photo).finally(() => photo.close())
  } catch {
    return failed('Não foi possível abrir esta foto. Use JPG, PNG, HEIC, AVIF ou WebP.')
  }
  if (!value) return failed('Nenhum QR Code encontrado. Aproxime o código e evite reflexos, ou digite a chave de acesso.')
  // Uma falha não interrompe o lote: a lista mostra quais fotos enviar de novo.
  for (let attempt = 0; ; attempt++) {
    try {
      await submit('qr_code', value)
      return true
    } catch (e) {
      if (!(e instanceof ApiError) || e.status === 401) throw e
      if (e.status !== 429 || attempt === 8 || gone.signal.aborted) return failed(e.message)
      // Lote grande: o servidor limita as capturas por minuto.
      progress.value = 'Muitas fotos seguidas. Continuando em instantes…'
      await new Promise((r) => setTimeout(r, 10_000))
    }
  }
}

async function importXml(selected: File[]) {
  // Arquivos grandes demais não são enviados: poderiam fazer o envio inteiro ser recusado.
  for (const f of selected.filter(isTooLarge)) add({ title: f.name, message: 'O arquivo passa de 2 MB.', failed: true })
  const valid = selected.filter((f) => !isTooLarge(f))
  if (platform.native) return queueFiles(valid)
  for (const group of chunkFiles(valid)) {
    const form = new FormData()
    for (const f of group) form.append('files', f, f.name)
    const { results } = await api<{ results: ImportResult[] }>('POST', '/nfce/import/xml', form)
    for (const r of results) {
      if (r.document && r.outcome) show({ outcome: r.outcome, document: r.document })
      else add({ title: r.fileName, message: r.error?.message ?? 'Não foi possível importar.', failed: true })
    }
  }
}

async function queueFiles(selected: File[]) {
  for (const f of selected) {
    try {
      await captures.capture('xml', await toBase64(f), f.name)
    } catch (e) {
      if (!(e instanceof ApiError)) throw e
      add({ title: f.name, message: e.message, failed: true })
    }
  }
}
</script>

<template>
  <div class="grid grid-cols-1 gap-5">
    <UiAlert v-if="!canCapture">Seu papel neste workspace permite apenas consultar notas.</UiAlert>
    <template v-else>
      <p class="px-1 text-sm text-muted">Por enquanto, somente NFC-e emitidas no Amazonas.</p>
      <div class="flex gap-1 rounded-2xl bg-line/60 p-1" role="group" aria-label="Forma de captura">
        <button
          v-for="m in methods"
          :key="m.id"
          type="button"
          :aria-pressed="method === m.id"
          class="min-h-11 flex-1 rounded-xl text-sm transition active:scale-[.97] font-semibold focus-visible:outline-2 focus-visible:outline-brand"
          :class="method === m.id ? 'bg-surface text-brand shadow-card' : 'text-muted hover:text-ink'"
          @click="method = m.id"
        >
          {{ m.label }}
        </button>
      </div>
      <UiAlert v-if="state.error" tone="error">{{ state.error }}</UiAlert>
      <UiCard>
        <div v-if="method === 'qr'" class="grid grid-cols-1 gap-4">
          <DropZone
            label="Foto do QR Code"
            title="Enviar fotos dos cupons"
            hint="Várias de uma vez, com um cupom por foto. JPG, PNG, HEIC, AVIF ou WebP, com o QR Code inteiro e nítido."
            :accept="PHOTO_TYPES"
            :busy="state.busy"
            :busy-text="progress || 'Enviando…'"
            @files="receive"
          />
          <QrScanner :busy="state.busy" @read="capture('qr_code', $event)" />
        </div>
        <div v-else class="grid grid-cols-1 gap-4">
          <UiInput
            v-model="key"
            label="Chave de acesso"
            autocomplete="off"
            autocapitalize="characters"
            spellcheck="false"
            maxlength="60"
            hint="Os 44 caracteres impressos perto do QR Code. Consulte na SEFAZ para salvar os itens; Capturar guarda só a identificação."
          />
          <div class="flex flex-wrap gap-2">
            <UiButton type="button" variant="secondary" class="justify-self-start" :busy="state.busy" :disabled="!key.trim()" @click="capture('access_key', key)">Capturar</UiButton>
            <UiButton type="button" class="justify-self-start" :busy="state.busy" :disabled="!key.trim()" @click="startSefazConsultation">Consultar na SEFAZ</UiButton>
          </div>
          <form v-if="challenge" class="grid grid-cols-1 gap-4 rounded-xl border border-line p-4" novalidate @submit.prevent="submitSefazConsultation">
            <p class="text-sm text-muted">Digite os quatro caracteres da imagem da SEFAZ. A nota é salva com os itens e os valores.</p>
            <img :src="challenge.image" alt="Imagem da SEFAZ com o código" class="max-h-24 w-fit rounded border border-line" />
            <UiInput v-model="captcha" label="Código da imagem" autocomplete="off" autocapitalize="characters" maxlength="4" spellcheck="false" :error="state.fields.captcha" />
            <div class="flex flex-wrap gap-2">
              <UiButton type="submit" :busy="state.busy" :disabled="captcha.trim().length !== 4">Buscar e salvar</UiButton>
              <UiButton variant="secondary" :busy="state.busy" @click="startSefazConsultation">Trocar imagem</UiButton>
            </div>
          </form>
        </div>
      </UiCard>
      <PendingCard v-if="platform.native" />
      <UiAlert v-if="batch" :tone="batch.failed ? undefined : 'success'">
        <p role="status">{{ batch.read === 1 ? '1 foto lida' : `${batch.read} fotos lidas` }}{{ batch.failed ? ` e ${batch.failed} com falha. Veja quais na lista abaixo.` : '.' }}</p>
      </UiAlert>
      <UiCard v-if="entries.length" title="Capturas desta visita">
        <ul class="divide-y divide-line" aria-live="polite">
          <li v-for="e in listed" :key="e.id" class="py-3">
            <div class="flex items-center justify-between gap-4">
              <div class="min-w-0">
                <p class="truncate font-medium">{{ e.title }}</p>
                <p class="text-sm" :class="e.failed ? 'text-danger' : 'text-muted'">
                  {{ e.message }}{{ e.document?.totalAmount ? ` ${formatMoney(e.document.totalAmount)}` : '' }}
                </p>
              </div>
              <div v-if="e.document" class="flex shrink-0 gap-4 text-sm font-medium text-brand">
                <RouterLink v-if="['xml', 'sefaz'].includes(e.document.dataSource)" :to="{ name: 'document', params: { id: e.document.id }, query: { aba: 'pdf' } }" class="py-2 underline-offset-4 hover:underline">Ver PDF</RouterLink>
                <RouterLink :to="{ name: 'document', params: { id: e.document.id } }" class="py-2 underline-offset-4 hover:underline">Ver nota</RouterLink>
              </div>
            </div>
            <SefazLink v-if="e.detail && e.detail.dataSource !== 'sefaz' && e.detail.lookup?.status !== 'pending'" :document="e.detail" class="mt-2" />
          </li>
        </ul>
      </UiCard>
    </template>
  </div>
</template>
