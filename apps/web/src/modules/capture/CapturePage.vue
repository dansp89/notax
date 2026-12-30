<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, useTemplateRef, watch } from 'vue'
import { UiAlert, UiButton, UiCard, UiInput } from '@notax/ui'
import { api, ApiError, type CaptureResult, type DocumentDetail, type DocumentSummary, type ImportResult } from '../../lib/api'
import { toBase64 } from '../../lib/base64'
import * as captures from '../../lib/captures'
import { formatMoney, issuerLabel } from '../../lib/labels'
import { followLookup } from '../../lib/lookup'
import { platform } from '../../lib/platform'
import { workspace } from '../../lib/session'
import { playFailed, playSaved, sounds, toggleSounds, wakeSounds } from '../../lib/sounds'
import { useAction } from '../../lib/useAction'
import { confirmAction } from '../../lib/dialog'
import ModalDialog from '../../components/ModalDialog.vue'
import SefazConsult from '../documents/SefazConsult.vue'
import CameraReader from './CameraReader.vue'
import { chunkFiles, isTooLarge } from './chunkFiles'
import { decodePhoto } from './decodeQr'
import DropZone from './DropZone.vue'
import { groupKey, isKey, isSure, type Reading } from './findKey'
import KeyEditor from './KeyEditor.vue'
import KeyPhoto from './KeyPhoto.vue'
import { loadPhoto, PHOTO_TYPES } from './loadPhoto'
import PendingCard from './PendingCard.vue'
import { keyFromPhoto, photoReaderName } from './photoReader'

type Method = 'qr' | 'key'
interface Entry {
  id: number
  title: string
  message: string
  failed: boolean
  document?: DocumentSummary
  /** Preenchido enquanto a nota ainda não tem os itens. */
  detail?: DocumentDetail
  completing?: boolean
  /** Leitura que a pessoa ainda precisa completar. */
  draft?: Reading
  /** Criada nesta visita: uma correção da chave pode substituí-la. */
  created?: boolean
}

const methods: { id: Method; label: string }[] = [
  { id: 'qr', label: 'QR Code' },
  { id: 'key', label: 'Chave' },
]
const messages = { created: 'Nota capturada.', completed: 'Nota já conhecida, agora com mais dados.', duplicate: 'Esta nota já estava salva.' }

const method = ref<Method>('qr')
const key = ref('')
/** Chave em consulta na SEFAZ. Vazia quando não há nenhuma. */
const consulting = ref('')
const entries = ref<Entry[]>([])
/** As falhas primeiro: em um lote grande, são elas que pedem atenção. */
const listed = computed(() => [...entries.value].sort((a, b) => Number(b.failed) - Number(a.failed)))
const progress = ref('')
const batch = ref<{ read: number; failed: number }>()
const { state, run } = useAction()
watch(() => state.error, (e) => e && playFailed())
const canCapture = computed(() => workspace.value && workspace.value.role !== 'viewer')
let next = 0
const filming = ref(false)
const service = ref('')
onMounted(async () => (service.value = await photoReaderName()))
/** Chaves lidas nesta visita que ainda esperam o código da imagem da SEFAZ. */
const waiting = new Set<string>()
const lookupMessages = { pending: 'Buscando os dados na SEFAZ…', done: 'Dados recebidos da SEFAZ.', failed: 'A SEFAZ não devolveu os dados.' }
const gone = new AbortController()
onBeforeUnmount(() => gone.abort())

function add(entry: Omit<Entry, 'id'>) {
  entries.value.unshift({ id: next++, ...entry })
  if (entry.failed) playFailed()
  return entries.value[0]!
}

function show(result: CaptureResult) {
  const entry = add({ title: issuerLabel(result.document), message: messages[result.outcome], failed: false, document: result.document, created: result.outcome === 'created' })
  if (result.outcome !== 'duplicate') playSaved()
  if (['xml', 'sefaz'].includes(result.document.dataSource)) return
  const known = entry.message
  void followLookup(
    result.document.id,
    (detail) => {
      entry.detail = detail
      entry.document = detail
      entry.title = issuerLabel(detail)
      entry.message = detail.lookup ? `${known} ${lookupMessages[detail.lookup.status]}` : known
      askNext()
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

/** Guarda uma leitura e devolve o motivo, se não deu. Espera quando o servidor limita as capturas por minuto. */
async function deliver(type: 'qr_code' | 'access_key', value: string): Promise<string | null> {
  if (type === 'access_key') waiting.add(value)
  for (let attempt = 0; ; attempt++) {
    try {
      await submit(type, value)
      return null
    } catch (e) {
      if (!(e instanceof ApiError) || e.status === 401) throw e
      if (e.status !== 429 || attempt === 8) return e.message
      if (progress.value) progress.value = 'Muitas fotos seguidas. Continuando em instantes…'
      await new Promise((r) => setTimeout(r, 10_000))
    }
  }
}

/** As leituras da câmera são enviadas em fila, sem parar a leitura do próximo cupom. */
let sending: Promise<unknown> = Promise.resolve()
function receiveReading(kind: 'qr' | 'key', value: string): Promise<boolean> {
  const sent = sending.then(async () => {
    const refused = await deliver(kind === 'qr' ? 'qr_code' : 'access_key', value).catch((e) => (e instanceof ApiError ? e.message : 'Não foi possível salvar. Mostre o cupom de novo.'))
    if (refused) add({ title: 'Cupom lido pela câmera', message: refused, failed: true })
    return !refused
  })
  sending = sent
  return sent
}

function capture(type: 'qr_code' | 'access_key', value: string) {
  return run(async () => {
    await submit(type, value)
    if (key.value === value) key.value = '' // preserva o que foi digitado durante a espera
  })
}

/** Chave aberta para conferir, e o que fazer com ela depois. */
const editor = useTemplateRef('editor')
const editing = ref<{ reading: Reading; done: (key: string) => unknown }>()
function edit(reading: Reading, done: (key: string) => unknown) {
  editing.value = { reading, done }
  editor.value?.show()
}
function edited(value: string) {
  const done = editing.value?.done
  editor.value?.close()
  void done?.(value)
}

/** Corrige a chave de uma nota já guardada. A antiga só é apagada com a confirmação da pessoa. */
const wrong = ref<Entry[]>([])
async function correct(from: string, to: string): Promise<boolean> {
  const before = entries.value.find((e) => e.document?.accessKey === from && e.created)
  if (!(await receiveReading('key', to))) return false
  if (before) wrong.value.push(before)
  void offerRemoval()
  return true
}
async function offerRemoval() {
  if (filming.value) return // a janela da câmera cobriria a pergunta
  for (let e = wrong.value.shift(); e; e = wrong.value.shift()) {
    const { id, accessKey } = e.document!
    const removed = await confirmAction(
      { title: 'Apagar a nota com a chave errada?', text: `A chave corrigida já foi salva. A antiga era ${groupKey(accessKey!)}.`, confirm: 'Apagar', cancel: 'Manter as duas', danger: true },
      () => api('DELETE', `/nfce/documents/${encodeURIComponent(id)}`),
    )
    if (!removed) continue
    entries.value = entries.value.filter((x) => x.document?.id !== id)
    waiting.delete(accessKey!)
  }
}
watch(filming, (on) => !on && void offerRemoval())

const editSaved = (e: Entry) => edit({ key: e.document!.accessKey!, doubts: [] }, (value) => value !== e.document!.accessKey && correct(e.document!.accessKey!, value))
const finishDraft = (e: Entry) =>
  edit(e.draft!, async (value) => {
    if (await receiveReading('key', value)) entries.value = entries.value.filter((x) => x.id !== e.id)
  })

/** A chave fotografada já segue para a consulta: falta só o código da imagem. */
function useKey(reading: Reading) {
  if (!isSure(reading)) return edit(reading, consultKey)
  consultKey(reading.key)
}
function consultKey(value: string) {
  key.value = groupKey(value)
  consulting.value = key.value
}

function consulted(result: CaptureResult) {
  show(result)
  if (key.value.trim() === consulting.value) key.value = ''
  consulting.value = ''
}

function completed(entry: Entry, { document }: CaptureResult) {
  entry.completing = false
  entry.detail = undefined
  entry.document = document
  entry.title = issuerLabel(document)
  entry.message = lookupMessages.done
  playSaved()
  if (document.accessKey) waiting.delete(document.accessKey)
  askNext()
}

/**
 * Só a pessoa sabe ler a imagem da SEFAZ. As consultas abrem sozinhas, uma de cada
 * vez, e nunca durante a leitura dos cupons.
 */
function askNext() {
  if (filming.value || progress.value || entries.value.some((e) => e.completing)) return
  const next = entries.value.findLast((e) => e.detail?.accessKey && waiting.has(e.detail.accessKey) && canComplete(e))
  if (next) next.completing = true
}
watch([filming, progress], askNext)

const canComplete = ({ detail }: Entry) => !!detail?.accessKey && !['xml', 'sefaz'].includes(detail.dataSource) && detail.lookup?.status !== 'pending'

/** Quem cancela uma consulta não quer ver a próxima: os botões continuam na lista. */
function cancelConsult(entry: Entry) {
  waiting.clear()
  entry.completing = false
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
  const failed = (message: string, draft?: Reading) => {
    add({ title: file.name || 'Foto', message, failed: true, draft })
    return false
  }
  await new Promise((r) => setTimeout(r, 30)) // deixa a tela mostrar o andamento
  const photo = await loadPhoto(file).catch(() => null)
  if (!photo) return failed('Não foi possível abrir esta foto. Use JPG, PNG, HEIC, AVIF ou WebP.')
  let type: 'qr_code' | 'access_key' = 'qr_code'
  let value: string | null
  try {
    value = await decodePhoto(photo).catch(() => null)
    if (!value) {
      type = 'access_key'
      progress.value = `${progress.value.replace(/…$/, '')}: QR Code ilegível, procurando a chave de acesso…`
      const reading = await keyFromPhoto(photo)
      if (reading && !isKey(reading.key)) return failed('A chave foi lida em parte. Complete os caracteres que faltam.', reading)
      value = reading?.key ?? null
    }
  } catch (e) {
    return failed(e instanceof ApiError ? e.message : 'O QR Code está ilegível, e o leitor da chave não abriu. Confira a conexão e envie a foto de novo.')
  } finally {
    photo.close()
  }
  if (!value) return failed('Nem o QR Code nem a chave de acesso puderam ser lidos. Fotografe de perto, sem reflexos, com um dos dois inteiro no quadro.')
  // Uma falha não interrompe o lote: a lista mostra quais fotos enviar de novo.
  const refused = await deliver(type, value)
  return refused ? failed(refused) : true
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
  <div class="grid grid-cols-1 gap-5" @pointerdown.passive="wakeSounds">
    <UiAlert v-if="!canCapture" tone="warning">Seu papel neste workspace permite apenas consultar notas.</UiAlert>
    <template v-else>
      <div class="-my-2 flex items-center gap-2 pl-1">
        <p class="mr-auto text-sm text-muted">Por enquanto, somente NFC-e emitidas no Amazonas.</p>
        <button type="button" :aria-pressed="sounds" aria-label="Sons da captura" :title="sounds ? 'Desligar os sons' : 'Ligar os sons'" class="grid size-11 shrink-0 cursor-pointer place-items-center rounded-full text-muted transition hover:bg-line/60 active:scale-95 focus-visible:outline-2 focus-visible:outline-brand" @click="toggleSounds">
          <svg viewBox="0 0 24 24" class="size-5" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 9.5v5h3.5L12 18.5v-13L7.5 9.5z" /><path :d="sounds ? 'M15.5 9a4 4 0 0 1 0 6M18 6.5a8 8 0 0 1 0 11' : 'm16 9.5 5 5m0-5-5 5'" /></svg>
        </button>
      </div>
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
            label="Foto do cupom"
            title="Enviar fotos dos cupons"
            :hint="`Várias de uma vez, com um cupom por foto. Se o QR Code não ler, o NotaX procura a chave de acesso na mesma foto.${service ? ` Fotos que o aparelho não conseguir ler são enviadas a ${service}.` : ''}`"
            :accept="PHOTO_TYPES"
            :busy="state.busy"
            :busy-text="progress || 'Enviando…'"
            @files="receive"
          />
          <CameraReader v-model:active="filming" :busy="state.busy" :service="service" :send="receiveReading" :correct="correct" />
        </div>
        <div v-else class="grid grid-cols-1 gap-4">
          <KeyPhoto :busy="state.busy" :service="service" @read="useKey" />
          <UiInput
            v-model="key"
            label="Chave de acesso"
            autocomplete="off"
            autocapitalize="characters"
            spellcheck="false"
            maxlength="60"
            hint="Ou digite os 44 caracteres impressos perto do QR Code. Consultar traz os itens da SEFAZ; Capturar guarda só a identificação."
          />
          <div v-if="!consulting" class="actions">
            <UiButton type="button" :busy="state.busy" :disabled="!key.trim()" @click="consulting = key.trim()">Consultar</UiButton>
            <UiButton type="button" variant="secondary" :busy="state.busy" :disabled="!key.trim()" @click="capture('access_key', key)">Capturar</UiButton>
          </div>
          <SefazConsult v-if="consulting" :key="consulting" :access-key="consulting" @saved="consulted" @close="consulting = ''" />
        </div>
      </UiCard>
      <ModalDialog ref="editor" label="Conferir a chave" keep>
        <KeyEditor v-if="editing" :reading="editing.reading" @confirm="edited" @cancel="editor?.close()" />
      </ModalDialog>
      <PendingCard v-if="platform.native" />
      <UiAlert v-if="batch" :tone="batch.failed ? 'warning' : 'success'">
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
            <button v-if="e.document?.accessKey && !e.completing" type="button" class="mt-1 block cursor-pointer rounded-lg py-1 text-left font-mono text-xs text-muted hover:text-ink focus-visible:outline-2 focus-visible:outline-brand" title="Corrigir a chave" @click="editSaved(e)">{{ groupKey(e.document.accessKey) }}</button>
            <UiButton v-if="e.draft" variant="secondary" class="mt-2" @click="finishDraft(e)">Completar a chave</UiButton>
            <template v-if="canComplete(e)">
              <SefazConsult v-if="e.completing" class="mt-3" :access-key="e.detail!.accessKey!" @saved="completed(e, $event)" @close="cancelConsult(e)" />
              <UiButton v-else variant="secondary" class="mt-2" @click="e.completing = true">Trazer os itens da SEFAZ</UiButton>
            </template>
          </li>
        </ul>
      </UiCard>
    </template>
  </div>
</template>
