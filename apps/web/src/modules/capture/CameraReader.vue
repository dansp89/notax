<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, useTemplateRef } from 'vue'
import { UiAlert, UiButton } from '@notax/ui'
import { ApiError } from '../../lib/api'
import { playFailed } from '../../lib/sounds'
import { platform } from '../../lib/platform'
import { applyTheme } from '../../lib/theme'
import AppIcon from '../../components/AppIcon.vue'
import { decodePhoto, frameDecoder } from './decodeQr'
import { groupKey, isKey, isSure, type Reading } from './findKey'
import { onScreen, type Found, type Place } from './frame'
import KeyEditor from './KeyEditor.vue'
import { backLenses, mainLens, openLens, savedLens, saveLens, type Lens } from './lens'
import { closingIn } from './idle'
import { createLive, look, sharpness } from './live'
import { askService, keyFromPhoto } from './photoReader'
import { seeKey } from './readKey'
import { createSequence, type Sighting } from './sequence'
import Viewfinder from './Viewfinder.vue'

type Target = 'qr' | 'key'

/** `send` guarda a nota e diz se deu certo. A câmera não espera por ela para ler o próximo cupom. */
const props = defineProps<{ busy: boolean; service: string; send: (kind: Target, value: string) => Promise<boolean>; correct: (from: string, to: string) => Promise<boolean> }>()
const active = defineModel<boolean>('active', { required: true })

/** Tempo sem ler até oferecer a foto. Antes disso, ela só distrairia: a leitura é automática. */
const PATIENCE = 6_000
/** O aparelho lê de graça e quase sempre basta: o serviço só entra depois deste tempo sem leitura. */
const LIVE_AFTER = { qr: 3_500, key: 1_500 }
const targets: { id: Target; label: string }[] = [
  { id: 'qr', label: 'QR Code' },
  { id: 'key', label: 'Chave de acesso' },
]

const dialog = useTemplateRef('dialog')
const screen = useTemplateRef('screen')
const video = useTemplateRef('video')
const target = ref<Target>('qr')
const struggling = ref(false)
const shooting = ref(false)
const holding = ref(false) // a foto de verdade ainda está sendo tirada
const frozen = ref(false) // a foto fica parada na tela
const closing = ref<number | null>(null) // segundos até fechar por falta de uso
const closed = ref(false)
const sending = ref(false)
const place = ref<Place>()
const torch = ref<boolean | null>(null) // nulo: aparelho sem lanterna
const zooms = ref<number[]>([])
const zoom = ref(1)
const lenses = ref<Lens[]>([])
const live = ref(localStorage.getItem('notax:live') !== 'off')
const switching = ref(false)
const focus = ref<{ x: number; y: number }>() // onde a pessoa tocou
const asking = ref(false)
/** Chave aberta para conferir. A câmera espera. `saved` é a de uma nota que já foi guardada. */
const review = ref<Reading & { saved?: boolean }>()
const last = ref('')
const error = ref('')
const notice = ref('')
const count = ref(0)
const flash = ref(false)
let sequence = createSequence()
let dim: ReturnType<typeof setTimeout> | undefined
let lose: ReturnType<typeof setTimeout> | undefined
let stream: MediaStream | undefined
let run = 0 // invalida leituras de uma sessão de câmera anterior
let since = 0
let hits = 0
let shots = 0
let touched = 0
let refocus = false
let canFocus = false
let refocused: ReturnType<typeof setTimeout> | undefined
let judge = createLive()
let decoder: ReturnType<typeof frameDecoder> | undefined
let watcher: ReturnType<typeof setInterval> | undefined

function stop() {
  run++
  stream?.getTracks().forEach((t) => t.stop())
  stream = undefined
  clearInterval(watcher)
  clearTimeout(refocused)
  focus.value = undefined
  decoder?.close()
  decoder = undefined
  if (document.fullscreenElement) void document.exitFullscreen().catch(() => {})
  if (dialog.value?.open) dialog.value.close()
  if (active.value) applyTheme() // devolve a cor da barra do aparelho
  active.value = false
  shooting.value = frozen.value = false
  shots++
  closing.value = null
  asking.value = false
  review.value = undefined
  sending.value = false
  place.value = undefined
  torch.value = null
  zooms.value = []
  zoom.value = 1
}
onBeforeUnmount(stop)

/** Aberta por muito tempo, a câmera não pode continuar ligada atrás de outro aplicativo. */
const hide = () => {
  if (document.hidden && stream) stop()
}
onMounted(() => document.addEventListener('visibilitychange', hide))
onBeforeUnmount(() => document.removeEventListener('visibilitychange', hide))

function aim(next: Target) {
  target.value = next
  thaw()
  struggling.value = false
  notice.value = ''
  place.value = undefined
  since = Date.now()
}

/** O quadro vai até o que foi achado e volta ao centro quando ele some da imagem. */
function follow(kind: Target, found?: Place) {
  if (!found || !video.value?.videoWidth) return
  place.value = onScreen(found, video.value, kind === 'qr' ? 1.15 : 1.08)
  if (kind === 'key') place.value.height += 16
  clearTimeout(lose)
  // A chave demora mais entre um quadro e outro.
  lose = setTimeout(() => (place.value = undefined), kind === 'qr' ? 700 : 4_000)
}

/** Mostra a imagem de uma lente. Falso quando a câmera foi fechada durante a espera. */
async function show(opened: MediaStream, current: number): Promise<boolean> {
  if (current !== run) {
    opened.getTracks().forEach((t) => t.stop())
    return false
  }
  stream = opened
  const track = opened.getVideoTracks()[0]
  const can = (track?.getCapabilities?.() ?? {}) as { torch?: boolean; zoom?: { min: number; max: number }; focusMode?: string[] }
  torch.value = can.torch ? false : null
  zoom.value = 1
  zooms.value = [1, 2, 3].filter((z) => can.zoom && z >= can.zoom.min && z <= can.zoom.max)
  refocus = !!can.focusMode?.includes('continuous')
  canFocus = !!can.focusMode?.includes('single-shot')
  if (refocus) void adjust().catch(() => {})
  video.value!.srcObject = opened
  await video.value!.play()
  return true
}

/** Toque para focar, como na câmera do celular. Depois, o foco volta a ser automático. */
async function focusAt(e: MouseEvent) {
  const v = video.value!
  if (!canFocus || frozen.value || !v.videoWidth) return
  const box = v.getBoundingClientRect(), x = e.clientX - box.left, y = e.clientY - box.top
  focus.value = { x, y }
  // Da tela para a imagem, que aparece ampliada e cortada nas sobras.
  const scale = Math.max(box.width / v.videoWidth, box.height / v.videoHeight)
  const point = { x: 0.5 + (x - box.width / 2) / scale / v.videoWidth, y: 0.5 + (y - box.height / 2) / scale / v.videoHeight }
  clearTimeout(refocused)
  await adjust({ focusMode: 'single-shot', pointsOfInterest: [point] }).catch(() => {})
  refocused = setTimeout(() => {
    focus.value = undefined
    if (stream) void adjust().catch(() => {})
  }, 3_000)
}

const lensInUse = () => stream?.getVideoTracks()[0]?.getSettings().deviceId ?? ''

async function openBest(current: number): Promise<boolean> {
  const saved = savedLens()
  const opened = saved ? await openLens(saved).catch(() => openLens()) : await openLens()
  if (!(await show(opened, current))) return false
  // Os nomes das lentes só aparecem depois da permissão.
  lenses.value = backLenses(await navigator.mediaDevices.enumerateDevices().catch(() => []))
  const main = mainLens(lenses.value)
  if (current !== run) return false
  return saved || !main || main.deviceId === lensInUse() ? true : use(main.deviceId, current)
}

/** O Android só abre uma lente por vez. Se a nova falhar, volta a que o aparelho escolher. */
async function use(id: string, current: number): Promise<boolean> {
  stream?.getTracks().forEach((t) => t.stop())
  return show(await openLens(id).catch(() => openLens()), current)
}

async function nextLens() {
  const at = lenses.value.findIndex((l) => l.deviceId === lensInUse())
  const next = lenses.value[(at + 1) % lenses.value.length]!
  switching.value = true
  try {
    if (await use(next.deviceId, run)) saveLens(next.deviceId)
  } catch {
    stop()
    error.value = 'Não foi possível abrir a câmera. Escolha uma foto do cupom.'
  } finally {
    switching.value = false
  }
}

async function start(first: Target) {
  stop()
  const current = ++run
  error.value = ''
  closed.value = false
  touched = Date.now()
  count.value = 0
  last.value = ''
  sequence = createSequence()
  judge = createLive()
  aim(first)
  active.value = true
  dialog.value?.showModal() // o botão voltar do Android fecha a janela aberta
  platform.themeChanged?.(true, '#000000')
  try {
    if (!(await openBest(current))) return
    // No navegador do celular, esconde também a barra de endereço. Onde não existe, a janela já ocupa a página.
    if (!platform.native && matchMedia('(pointer: coarse)').matches) void screen.value?.requestFullscreen?.().catch(() => {})
  } catch (e) {
    if (current !== run) return
    stop()
    const denied = (e as DOMException).name === 'NotAllowedError'
    if (!denied && first === 'qr' && platform.native) return scanWithDevice()
    error.value = denied
      ? `Permita o uso da câmera nas configurações do ${platform.native ? 'aparelho' : 'navegador'} ou escolha uma foto do cupom.`
      : 'Não foi possível abrir a câmera. Escolha uma foto do cupom.'
    return
  }
  since = Date.now()
  watcher = setInterval(() => {
    struggling.value = Date.now() - since > PATIENCE
    closing.value = shooting.value ? null : closingIn(Date.now() - Math.max(since, touched), !!review.value)
    if (closing.value === 0) {
      stop()
      closed.value = true
      return
    }
    void watchLive(current)
  }, 500)
  decoder?.close()
  const { read: decode } = (decoder = frameDecoder())
  while (current === run) {
    if (!frozen.value && !review.value) {
      const wanted = target.value
      const { value, place: seen } = await (wanted === 'qr' ? decode(video.value!) : readFrame()).catch((): Found => {
        if (wanted === 'key') notice.value = 'O leitor da chave não abriu. Confira a conexão ou toque em Tirar foto.'
        return { value: null }
      })
      if (current !== run) return
      if (wanted === target.value) follow(wanted, seen)
      // Quem trocou de alvo no meio da leitura não quer mais o resultado dela.
      if (!value) sequence.miss()
      else if (wanted === target.value && !frozen.value && !review.value) hit(wanted, value)
    }
    await new Promise((r) => setTimeout(r, 150))
  }
}

/** Com o serviço ligado, lê também o quadro que o aparelho não conseguiu, sem ninguém tocar em nada. */
async function watchLive(current: number) {
  if (!props.service || !live.value || asking.value || frozen.value || review.value || Date.now() - since < LIVE_AFTER[target.value]) return
  asking.value = true // também impede dois quadros ao mesmo tempo
  const before = hits
  let frame: ImageBitmap | undefined
  try {
    frame = (await grab())?.frame
    if (!frame || current !== run || !judge.offer(look(frame))) return
    sending.value = true
    const reading = await askService(frame, true)
    // Enquanto a resposta vinha, o aparelho pode ter lido, ou a pessoa ter passado ao próximo.
    if (current === run && before === hits && !frozen.value && !review.value) receive(reading)
  } catch (e) {
    if (current !== run) return
    judge.failed()
    if (judge.tired) notice.value = 'Não deu para ler ao vivo. Aproxime do cupom e toque em Tirar foto.'
    else if (e instanceof ApiError && ['NETWORK_ERROR', 'PHOTO_READER_FAILED'].includes(e.code)) notice.value = e.message
    else if (e instanceof ApiError && e.code !== 'KEY_NOT_FOUND') {
      live.value = false
      notice.value = `${e.message} A leitura por IA foi desligada; toque em IA para ligar de novo.`
    }
  } finally {
    frame?.close()
    if (current === run) {
      asking.value = false
      if (!shooting.value) sending.value = false
    }
  }
}

function toggleLive() {
  live.value = !live.value
  localStorage.setItem('notax:live', live.value ? 'on' : 'off')
  judge = createLive()
  notice.value = ''
}

/** Um cupom por vez, sem fechar: a pessoa passa um atrás do outro. */
function hit(kind: Target, value: string): Sighting {
  const sighting = sight(value)
  if (sighting === 'new') accept(kind, value)
  return sighting
}

function sight(value: string): Sighting {
  since = Date.now()
  hits++
  judge.read()
  struggling.value = false
  const sighting = sequence.see(value)
  if (sighting === 'again') notice.value = 'Este cupom já foi lido. Aponte para o próximo.'
  return sighting
}

/** Uma leitura com dúvida passa pela pessoa antes de virar nota. */
function receive(reading: Reading): Sighting {
  if (isSure(reading)) return hit('key', reading.key)
  const sighting = isKey(reading.key) ? sight(reading.key) : 'new'
  if (sighting === 'new') review.value = reading
  return sighting
}

function dismiss() {
  // Mostrar o mesmo cupom de novo abre a conferência outra vez.
  if (review.value && !review.value.saved) sequence.fail(review.value.key)
  review.value = undefined
  resume()
}

function resume() {
  thaw()
  since = Date.now()
  judge.read()
}

function settle(value: string) {
  const before = review.value!
  review.value = undefined
  resume()
  if (!before.saved) {
    sequence.see(value)
    return accept('key', value)
  }
  if (value === before.key) return
  sequence.see(value)
  last.value = value
  notice.value = 'Chave corrigida.'
  const current = run
  void props.correct(before.key, value).then((ok) => {
    if (!ok && current === run) notice.value = 'A correção não foi salva. Feche a câmera para ver o motivo.'
  })
}

function accept(kind: Target, value: string) {
  last.value = value.match(/\d{6}[A-Z0-9]{12}\d{26}/)?.[0] ?? ''
  count.value++
  notice.value = 'Cupom lido. Aponte para o próximo.'
  navigator.vibrate?.(80)
  flash.value = true
  clearTimeout(dim)
  dim = setTimeout(() => (flash.value = false), 900)
  const [current, reading] = [run, sequence]
  void props.send(kind, value).then((sent) => {
    if (sent) return
    reading.fail(value)
    if (current !== run) return
    count.value--
    last.value = ''
    notice.value = 'O último cupom não foi salvo. Feche a câmera para ver o motivo.'
  })
}

/**
 * A imagem congela no toque, e a pessoa pode baixar o celular. A foto de verdade chega
 * um instante depois e pode sair tremida: vale a mais nítida entre ela e o quadro congelado.
 */
async function shoot() {
  const current = run, shot = ++shots
  const over = () => current !== run || shot !== shots
  video.value!.pause()
  frozen.value = shooting.value = holding.value = true
  place.value = undefined
  notice.value = ''
  navigator.vibrate?.(30)
  const taken: ImageBitmap[] = []
  try {
    taken.push(await createImageBitmap(video.value!))
    const still = await takePhoto()
    if (still) taken.push(still)
    if (over()) return
    holding.value = false
    const [best, other] = taken.map((image) => ({ image, sharp: sharpness(image) })).sort((x, y) => y.sharp - x.sharp).map((x) => x.image)
    const code = (await decodePhoto(best!, [1200]).catch(() => null)) ?? (other && (await decodePhoto(other, []).catch(() => null)))
    if (over()) return
    const reading = code ? null : await keyFromPhoto(best!, () => !over() && (sending.value = true))
    if (over()) return
    if (!code && !reading) {
      notice.value = 'Não deu para ler esta foto. Aproxime até os 44 números ocuparem a tela, sem reflexos.'
      playFailed()
      return
    }
    if ((code ? hit('qr', code) : receive(reading!)) !== 'new') notice.value = 'Este cupom já foi lido. Aponte para o próximo.'
    // Com a chave aberta para corrigir, a foto continua atrás, para comparar.
    if (!review.value) thaw()
  } catch (e) {
    if (over()) return
    notice.value = e instanceof ApiError ? e.message : 'Não foi possível ler a foto. Confira a conexão e tente de novo.'
    playFailed()
  } finally {
    taken.forEach((image) => image.close())
    if (!over()) shooting.value = sending.value = false
  }
}

/** Volta à imagem ao vivo. Uma leitura em andamento deixa de valer. */
function thaw() {
  if (!frozen.value) return
  shots++
  frozen.value = shooting.value = sending.value = false
  since = Date.now()
  void video.value?.play().catch(() => {})
}
function retake() {
  notice.value = ''
  thaw()
}

interface StillCamera {
  getPhotoCapabilities(): Promise<{ imageWidth?: { max: number }; imageHeight?: { max: number } }>
  takePhoto(settings?: { imageWidth: number; imageHeight: number }): Promise<Blob>
}
async function takePhoto(): Promise<ImageBitmap | null> {
  const Still = (globalThis as { ImageCapture?: new (track: MediaStreamTrack) => StillCamera }).ImageCapture
  const track = stream?.getVideoTracks()[0]
  if (Still && track) {
    // Demorando, a pessoa já mexeu o celular, e a foto seria de outra coisa: serve o quadro congelado.
    const photo = await Promise.race([takeLargest(new Still(track)), new Promise<null>((r) => setTimeout(r, 2_000, null))]).catch(() => null)
    const image = photo && (await createImageBitmap(photo).catch(() => null))
    if (image && image.width * image.height >= video.value!.videoWidth * video.value!.videoHeight) return image
    image?.close()
  }
  return null
}

/** Sem pedir o tamanho, o Android entrega a menor foto que a câmera faz. */
async function takeLargest(camera: StillCamera): Promise<Blob> {
  const { imageWidth, imageHeight } = await camera.getPhotoCapabilities()
  return camera.takePhoto(imageWidth?.max && imageHeight?.max ? { imageWidth: imageWidth.max, imageHeight: imageHeight.max } : undefined)
}

/** Só o que aparece na tela: a imagem da câmera é maior que ela. */
async function grab() {
  const { videoWidth: w, videoHeight: h, clientWidth, clientHeight } = video.value!
  if (!w || !h || !clientWidth || !clientHeight) return
  const scale = Math.max(clientWidth / w, clientHeight / h)
  const width = Math.min(w, Math.round(clientWidth / scale)), height = Math.min(h, Math.round(clientHeight / scale))
  const left = Math.floor((w - width) / 2), top = Math.floor((h - height) / 2)
  return { left, top, frame: await createImageBitmap(video.value!, left, top, width, height) }
}

async function readFrame(): Promise<Found> {
  const grabbed = await grab()
  if (!grabbed) return { value: null }
  const { frame, left, top } = grabbed
  const { value, place: seen } = await seeKey(frame).finally(() => frame.close())
  return { value, place: seen && { ...seen, x: seen.x + left, y: seen.y + top } }
}

/** Reserva para o aparelho que não abre a câmera dentro do aplicativo. */
async function scanWithDevice() {
  try {
    const value = await platform.native!.scan()
    if (value) await props.send('qr', value)
  } catch {
    error.value = 'Não foi possível abrir a câmera. Confira a permissão nas configurações do aparelho ou escolha uma foto do cupom.'
  }
}

/** Cada ajuste substitui o anterior: vão sempre juntos. */
const adjust = (extra: object = {}) => {
  const all = { ...(refocus && { focusMode: 'continuous' }), ...(torch.value !== null && { torch: torch.value }), ...(zooms.value.length && { zoom: zoom.value }), ...extra }
  return stream?.getVideoTracks()[0]?.applyConstraints({ advanced: [all as MediaTrackConstraintSet] }) ?? Promise.resolve()
}

async function toggleTorch() {
  torch.value = !torch.value
  await adjust().catch(() => (torch.value = null))
}

async function nextZoom() {
  zoom.value = zooms.value[(zooms.value.indexOf(zoom.value) + 1) % zooms.value.length]!
  await adjust().catch(() => (zooms.value = []))
}
</script>

<template>
  <div class="grid grid-cols-1 gap-4">
    <UiAlert v-if="error" tone="error">{{ error }}</UiAlert>
    <UiAlert v-if="closed" tone="info">A câmera foi fechada por falta de uso.</UiAlert>
    <div class="actions">
      <UiButton :disabled="busy" @click="start('qr')">Abrir câmera</UiButton>
      <UiButton variant="secondary" :disabled="busy" @click="start('key')">Ler chave</UiButton>
    </div>
    <dialog ref="dialog" aria-label="Câmera" class="m-0 h-dvh max-h-none w-screen max-w-none overflow-hidden bg-black text-white" @close="active && stop()">
      <div ref="screen" class="relative h-full w-full overflow-hidden bg-black" @pointerdown.passive="touched = Date.now()">
        <video ref="video" muted playsinline class="absolute inset-0 h-full w-full object-cover" @click="focusAt" />
        <span v-if="focus" class="pointer-events-none absolute size-16 -translate-1/2 rounded-full border-2 border-white" :style="{ left: `${focus.x}px`, top: `${focus.y}px` }" aria-hidden="true" />
        <div v-if="shooting" class="camera-reading" aria-hidden="true" />
        <Viewfinder v-if="!frozen" :wide="target === 'key'" :place="place" :done="flash" />

        <div class="absolute inset-x-0 top-0 flex items-center justify-between gap-3 px-4 pt-[calc(var(--safe-top)+0.75rem)]">
          <button type="button" class="camera-button" :class="{ 'px-5': count }" :aria-label="count ? 'Concluir' : 'Fechar câmera'" @click="stop">
            <template v-if="count">Concluir</template>
            <AppIcon v-else name="close" />
          </button>
          <p v-if="count" class="rounded-full px-3 py-1.5 text-sm font-medium transition-colors" :class="flash ? 'bg-success-strong' : 'bg-black/60'">{{ count === 1 ? '1 cupom lido' : `${count} cupons lidos` }}</p>
          <div class="flex min-w-12 gap-2">
          <button v-if="lenses.length > 1" type="button" class="camera-button" :disabled="switching" aria-label="Trocar a lente" title="Trocar a lente" @click="nextLens"><AppIcon name="rotate" /></button>
          <button v-if="service" type="button" class="camera-button gap-1.5 pr-4 pl-3" :class="live && 'camera-button-on'" :aria-pressed="live" :title="`Leitura ao vivo por ${service}`" aria-label="Leitura por IA ao vivo" @click="toggleLive">
            <AppIcon name="spark" :class="sending && 'animate-pulse'" />IA
          </button>
          </div>
        </div>

        <div class="absolute inset-x-0 bottom-0 grid grid-cols-1 justify-items-center gap-4 px-4 pb-[calc(var(--safe-bottom)+1.25rem)]">
          <p class="max-w-md rounded-2xl bg-black/65 px-4 py-2 text-center text-sm text-balance" role="status">
            <template v-if="closing !== null">Ainda está aí? A câmera fecha em {{ closing }} s. Toque na tela para continuar.</template>
            <template v-else-if="notice">{{ notice }}</template>
            <template v-else-if="sending">{{ service }} está lendo a imagem. {{ frozen ? 'Pode baixar o celular.' : 'Segure firme…' }}</template>
            <template v-else-if="shooting">{{ holding ? 'Segure firme…' : 'Lendo a foto. Pode baixar o celular.' }}</template>
            <template v-else-if="target === 'key' && place">Chave encontrada. Segure firme…</template>
            <template v-else-if="struggling">Não leu? Afaste um pouco, toque na imagem para focar ou tire uma foto.</template>
            <template v-else-if="target === 'key'">Deixe os 44 números inteiros na tela. A leitura é automática.</template>
            <template v-else>Aponte para o QR Code do cupom.</template>
          </p>
          <button v-if="last && !frozen" type="button" class="max-w-md cursor-pointer rounded-2xl bg-white px-4 py-2 text-center font-mono text-sm text-black active:scale-[.98] focus-visible:outline-2 focus-visible:outline-brand" :aria-label="`Corrigir a chave ${groupKey(last)}`" @click="review = { key: last, doubts: [], saved: true }">
            {{ groupKey(last) }}
            <span class="block font-sans text-xs text-neutral-600">Toque para corrigir</span>
          </button>
          <div class="flex w-full max-w-sm gap-1 rounded-2xl bg-black/60 p-1" role="group" aria-label="O que a câmera lê">
            <button
              v-for="t in targets"
              :key="t.id"
              type="button"
              :aria-pressed="target === t.id"
              class="min-h-11 flex-1 rounded-xl text-sm font-medium transition active:scale-[.97] focus-visible:outline-2 focus-visible:outline-white"
              :class="target === t.id ? 'bg-white text-black' : 'text-white'"
              @click="aim(t.id)"
            >
              {{ t.label }}
            </button>
          </div>
          <div class="grid min-h-12 w-full max-w-sm grid-cols-[1fr_auto_1fr] items-center justify-items-center">
            <button v-if="torch !== null" type="button" class="camera-button" :class="torch && 'camera-button-on'" :aria-pressed="torch" aria-label="Lanterna" @click="toggleTorch"><AppIcon name="torch" /></button>
            <span v-else />
            <button v-if="shooting" type="button" class="camera-button px-5" @click="retake">Cancelar</button>
            <button v-else-if="frozen" type="button" class="camera-button camera-button-on gap-2 pr-5 pl-4" @click="retake"><AppIcon name="camera" />Tirar outra</button>
            <button v-else-if="struggling" type="button" class="camera-button camera-button-on gap-2 pr-5 pl-4" @click="shoot"><AppIcon name="camera" />Tirar foto</button>
            <span v-else />
            <button v-if="zooms.length > 1" type="button" class="camera-button" :class="zoom > 1 && 'camera-button-on'" :aria-label="`Zoom ${zoom} vezes`" @click="nextZoom">{{ zoom }}×</button>
          </div>
        </div>
        <div v-if="review" class="absolute inset-x-0 bottom-0 mx-auto max-h-full max-w-xl overflow-y-auto overscroll-contain rounded-t-3xl bg-canvas px-4 pt-5 pb-[calc(var(--safe-bottom)+1.25rem)] text-ink">
          <KeyEditor :reading="review" @confirm="settle" @cancel="dismiss" />
        </div>
      </div>
    </dialog>
  </div>
</template>
