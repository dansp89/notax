<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { UiAlert, UiButton, UiCard, UiInput } from '@notax/ui'
import { api, apiText, ApiError, type CaptureResult, type DocumentDetail, type DocumentSummary, type ImportResult } from '../../lib/api'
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

type Method = 'qr' | 'key' | 'xml'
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
  { id: 'xml', label: 'XML' },
]
const messages = { created: 'Nota capturada.', completed: 'Nota já conhecida, agora com mais dados.', duplicate: 'Esta nota já estava salva.' }

const method = ref<Method>('qr')
const key = ref('')
const captcha = ref('')
const challenge = ref<{ sessionId: string; image: string; mediaType: string } | null>(null)
const sefazHTML = ref('')
const entries = ref<Entry[]>([])
const progress = ref('')
const { state, run } = useAction()
const canCapture = computed(() => workspace.value && workspace.value.role !== 'viewer')
let next = 0
const lookupMessages = { pending: 'Buscando os dados na SEFAZ…', done: 'Dados recebidos da SEFAZ.', failed: 'A SEFAZ não devolveu os dados.' }
const gone = new AbortController()
onBeforeUnmount(() => gone.abort())
const sefazPreview = computed(() => {
  if (!sefazHTML.value) return ''
  const base = '<base href="https://sistemas.sefaz.am.gov.br/nfceweb/">'
  return /<head[^>]*>/i.test(sefazHTML.value)
    ? sefazHTML.value.replace(/<head[^>]*>/i, (head) => `${head}${base}`)
    : `${base}${sefazHTML.value}`
})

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

function startSefazConsultation() {
  return run(async () => {
    challenge.value = await api<{ sessionId: string; image: string; mediaType: string }>('POST', '/nfce/sefaz/consultations/challenge')
    captcha.value = ''
    sefazHTML.value = ''
  })
}

function submitSefazConsultation() {
  if (!challenge.value) return
  return run(async () => {
    sefazHTML.value = await apiText('POST', '/nfce/sefaz/consultations', {
      sessionId: challenge.value!.sessionId,
      accessKey: key.value.trim(),
      captcha: captcha.value.trim(),
    })
    challenge.value = null
    captcha.value = ''
  })
}

const isXml = (f: File) => /\.xml$/i.test(f.name) || /^(text|application)\/xml$/.test(f.type)

/** Fotos e XML podem vir juntos: cada arquivo segue o seu caminho, em qualquer aba. */
function receive(selected: File[]) {
  return run(async () => {
    const xml = selected.filter(isXml), photos = selected.filter((f) => !isXml(f))
    try {
      for (const [i, f] of photos.entries()) {
        progress.value = photos.length > 1 ? `Lendo foto ${i + 1} de ${photos.length}…` : 'Lendo a foto…'
        await importPhoto(f)
      }
      progress.value = 'Importando…'
      if (xml.length) await importXml(xml)
    } finally {
      progress.value = ''
    }
  })
}

async function importPhoto(file: File) {
  const failed = (message: string) => void add({ title: file.name || 'Foto', message, failed: true })
  await new Promise((r) => setTimeout(r, 30)) // deixa a tela mostrar o andamento
  let value: string | null
  try {
    const photo = await loadPhoto(file)
    value = await decodePhoto(photo).finally(() => photo.close())
  } catch {
    return failed('Não foi possível abrir esta foto. Use JPG, PNG, HEIC, AVIF ou WebP.')
  }
  if (!value) return failed('Nenhum QR Code encontrado. Aproxime o código e evite reflexos, ou digite a chave de acesso.')
  try {
    await submit('qr_code', value)
  } catch (e) {
    // A recusa de uma foto não interrompe as demais; sem conexão, todas parariam.
    if (!(e instanceof ApiError) || e.status !== 422) throw e
    failed(e.message)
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
            hint="JPG, PNG, HEIC, AVIF ou WebP. O QR Code precisa aparecer inteiro e nítido."
            :accept="PHOTO_TYPES"
            :busy="state.busy"
            :busy-text="progress || 'Enviando…'"
            @files="receive"
          />
          <QrScanner :busy="state.busy" @read="capture('qr_code', $event)" />
        </div>
        <div v-else-if="method === 'key'" class="grid grid-cols-1 gap-4">
          <UiInput
            v-model="key"
            label="Chave de acesso"
            autocomplete="off"
            autocapitalize="characters"
            spellcheck="false"
            maxlength="60"
            hint="Informe os 44 dígitos da chave. Você pode salvar a identificação ou consultar a página completa da SEFAZ."
          />
          <div class="flex flex-wrap gap-2">
            <UiButton type="button" variant="secondary" class="justify-self-start" :busy="state.busy" :disabled="!key.trim()" @click="capture('access_key', key)">Capturar</UiButton>
            <UiButton type="button" class="justify-self-start" :busy="state.busy" :disabled="!key.trim()" @click="startSefazConsultation">Consultar na SEFAZ</UiButton>
          </div>
          <div v-if="challenge" class="grid grid-cols-1 gap-4 rounded-xl border border-line p-4">
            <p class="text-sm text-muted">Digite os quatro caracteres exibidos pela SEFAZ para continuar.</p>
            <img :src="challenge.image" alt="CAPTCHA da SEFAZ" class="max-h-24 w-fit rounded border border-line" />
            <UiInput v-model="captcha" label="Código da imagem" autocomplete="off" autocapitalize="characters" maxlength="4" spellcheck="false" />
            <UiButton type="button" class="justify-self-start" :busy="state.busy" :disabled="captcha.trim().length !== 4" @click="submitSefazConsultation">Enviar chave e código</UiButton>
          </div>
          <div v-if="sefazHTML" class="grid grid-cols-1 gap-2">
            <h3 class="font-semibold">Resposta da SEFAZ</h3>
            <iframe
              :srcdoc="sefazPreview"
              title="Resposta original da consulta da SEFAZ-AM"
              sandbox=""
              class="h-[70vh] min-h-96 w-full rounded-xl border border-line bg-white"
            />
          </div>
        </div>
        <div v-else class="grid grid-cols-1 gap-4">
          <p class="text-sm text-muted">O XML traz a nota completa: itens, tributos e pagamentos. Peça o arquivo ao estabelecimento.</p>
          <DropZone
            label="Arquivos XML"
            title="Enviar arquivos XML"
            hint="Vários de uma vez, com até 2 MB cada."
            accept=".xml,text/xml,application/xml"
            :busy="state.busy"
            :busy-text="progress || 'Importando…'"
            @files="receive"
          />
        </div>
      </UiCard>
      <PendingCard v-if="platform.native" />
      <UiCard v-if="entries.length" title="Capturas desta visita">
        <ul class="divide-y divide-line" aria-live="polite">
          <li v-for="e in entries" :key="e.id" class="py-3">
            <div class="flex items-center justify-between gap-4">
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
            </div>
            <SefazLink v-if="e.detail && e.detail.dataSource !== 'sefaz' && e.detail.lookup?.status !== 'pending'" :document="e.detail" class="mt-2" />
          </li>
        </ul>
      </UiCard>
    </template>
  </div>
</template>
