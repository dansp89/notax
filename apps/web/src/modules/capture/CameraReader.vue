<script setup lang="ts">
import { nextTick, onBeforeUnmount, ref, useTemplateRef } from 'vue'
import { UiAlert, UiButton } from '@notax/ui'
import { platform } from '../../lib/platform'
import { frameDecoder } from './decodeQr'
import { readKey } from './readKey'

type Target = 'qr' | 'key'

defineProps<{ busy: boolean }>()
const emit = defineEmits<{ qr: [value: string]; key: [value: string] }>()

/** Tempo procurando o QR Code até sugerir a chave de acesso. */
const PATIENCE = 6_000
const targets: { id: Target; label: string }[] = [
  { id: 'qr', label: 'QR Code' },
  { id: 'key', label: 'Chave de acesso' },
]

const box = useTemplateRef('box')
const video = useTemplateRef('video')
const active = ref(false)
const target = ref<Target>('qr')
const struggling = ref(false)
const shooting = ref(false)
const torch = ref<boolean | null>(null) // nulo: aparelho sem lanterna
const error = ref('')
const notice = ref('')
let stream: MediaStream | undefined
let run = 0 // invalida leituras de uma sessão de câmera anterior
let since = 0

function stop() {
  run++
  stream?.getTracks().forEach((t) => t.stop())
  stream = undefined
  active.value = false
  shooting.value = false
  torch.value = null
}
onBeforeUnmount(stop)

function aim(next: Target) {
  target.value = next
  struggling.value = false
  notice.value = ''
  since = Date.now()
}

async function start(first: Target) {
  stop()
  const current = ++run
  error.value = ''
  aim(first)
  active.value = true
  // No celular, ela abriria atrás do menu de baixo.
  void nextTick(() => box.value?.scrollIntoView({ block: 'center', behavior: 'smooth' }))
  try {
    const opened = await navigator.mediaDevices.getUserMedia({
      video: { facingMode: 'environment', width: { ideal: 1920 }, height: { ideal: 1080 } },
    })
    if (current !== run) return opened.getTracks().forEach((t) => t.stop())
    stream = opened
    const track = opened.getVideoTracks()[0]
    if ((track?.getCapabilities?.() as { torch?: boolean } | undefined)?.torch) torch.value = false
    video.value!.srcObject = opened
    await video.value!.play()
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
  const decode = frameDecoder()
  while (current === run) {
    if (!shooting.value) {
      const wanted = target.value
      const value = await (wanted === 'qr' ? decode(video.value!) : readFrame(true)).catch(() => {
        if (wanted === 'key') notice.value = 'O leitor da chave não abriu. Confira a conexão.'
        return null
      })
      // Quem trocou de alvo no meio da leitura não quer mais o resultado dela.
      if (value && current === run && wanted === target.value) return finish(wanted, value)
      if (wanted === 'qr' && target.value === 'qr') struggling.value = Date.now() - since > PATIENCE
    }
    await new Promise((r) => setTimeout(r, 150))
  }
}

function finish(kind: Target, value: string) {
  stop()
  navigator.vibrate?.(80)
  if (kind === 'qr') emit('qr', value)
  else emit('key', value)
}

/** Lê com calma o quadro deste instante, também de lado ou de cabeça para baixo. */
async function shoot() {
  const current = run
  shooting.value = true
  notice.value = ''
  try {
    const key = await readFrame(false)
    if (current !== run) return
    if (key) return finish('key', key)
    notice.value = 'Não deu para ler. Aproxime até os 44 números ocuparem o quadro, sem reflexos.'
  } catch {
    if (current === run) notice.value = 'O leitor da chave não abriu. Confira a conexão.'
  } finally {
    if (current === run) shooting.value = false
  }
}

/** Só o que aparece na tela: a imagem da câmera é maior que o quadro. */
async function readFrame(quick: boolean): Promise<string | null> {
  const { videoWidth: w, videoHeight: h, clientWidth, clientHeight } = video.value!
  if (!w || !h || !clientWidth || !clientHeight) return null
  const scale = Math.max(clientWidth / w, clientHeight / h)
  const width = Math.min(w, Math.round(clientWidth / scale)), height = Math.min(h, Math.round(clientHeight / scale))
  const frame = await createImageBitmap(video.value!, Math.floor((w - width) / 2), Math.floor((h - height) / 2), width, height)
  return readKey(frame, quick).finally(() => frame.close())
}

/** Reserva para o aparelho que não abre a câmera dentro do aplicativo. */
async function scanWithDevice() {
  try {
    const value = await platform.native!.scan()
    if (value) emit('qr', value)
  } catch {
    error.value = 'Não foi possível abrir a câmera. Confira a permissão nas configurações do aparelho ou escolha uma foto do cupom.'
  }
}

async function toggleTorch() {
  const next = !torch.value
  try {
    await stream?.getVideoTracks()[0]?.applyConstraints({ advanced: [{ torch: next } as MediaTrackConstraintSet] })
    torch.value = next
  } catch {
    torch.value = null
  }
}
</script>

<template>
  <div ref="box" class="grid grid-cols-1 gap-4">
    <UiAlert v-if="error" tone="error">{{ error }}</UiAlert>
    <div v-show="active" class="relative overflow-hidden rounded-xl bg-black">
      <video ref="video" muted playsinline class="aspect-square w-full object-cover md:aspect-video" />
      <div class="pointer-events-none absolute inset-0 m-auto rounded-2xl border-4 border-white/80" :class="target === 'qr' ? 'aspect-square h-3/5' : 'h-1/3 w-[94%]'" />
      <div class="absolute inset-x-3 bottom-3 flex gap-1 rounded-2xl bg-black/70 p-1" role="group" aria-label="O que a câmera lê">
        <button
          v-for="t in targets"
          :key="t.id"
          type="button"
          :aria-pressed="target === t.id"
          class="min-h-11 flex-1 rounded-xl text-sm font-semibold transition active:scale-[.97] focus-visible:outline-2 focus-visible:outline-white"
          :class="target === t.id ? 'bg-white text-black' : 'text-white'"
          @click="aim(t.id)"
        >
          {{ t.label }}
        </button>
      </div>
    </div>
    <template v-if="active">
      <p class="text-sm text-muted" role="status">
        <template v-if="notice">{{ notice }}</template>
        <template v-else-if="shooting">Lendo a chave…</template>
        <template v-else-if="target === 'key'">Deixe os 44 números inteiros dentro do quadro. A leitura é automática.</template>
        <template v-else-if="struggling">O QR Code não está lendo? Toque em <strong class="text-ink">Chave de acesso</strong> e aponte para os 44 números.</template>
        <template v-else>Enquadre o QR Code impresso na nota.</template>
      </p>
    </template>
    <div class="flex flex-wrap gap-3">
      <template v-if="!active">
        <UiButton :disabled="busy" @click="start('qr')">Abrir câmera</UiButton>
        <UiButton variant="secondary" :disabled="busy" @click="start('key')">Ler chave de acesso</UiButton>
      </template>
      <template v-else>
        <UiButton v-if="target === 'key'" :busy="shooting" @click="shoot">Tirar foto</UiButton>
        <UiButton variant="secondary" @click="stop">Fechar câmera</UiButton>
      </template>
      <UiButton v-if="torch !== null" variant="secondary" :aria-pressed="torch" @click="toggleTorch">
        {{ torch ? 'Apagar lanterna' : 'Acender lanterna' }}
      </UiButton>
    </div>
  </div>
</template>
