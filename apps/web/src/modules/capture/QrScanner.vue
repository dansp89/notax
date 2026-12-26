<script setup lang="ts">
import { onBeforeUnmount, ref, useTemplateRef } from 'vue'
import { UiAlert, UiButton } from '@notax/ui'
import { platform } from '../../lib/platform'
import { decodePhoto, frameDecoder } from './decodeQr'

defineProps<{ busy: boolean }>()
const emit = defineEmits<{ read: [value: string] }>()

const video = useTemplateRef('video')
const picker = useTemplateRef('picker')
const active = ref(false)
const torch = ref<boolean | null>(null) // nulo: aparelho sem lanterna
const error = ref('')
let stream: MediaStream | undefined
let run = 0 // invalida leituras de uma sessão de câmera anterior

function stop() {
  run++
  stream?.getTracks().forEach((t) => t.stop())
  stream = undefined
  active.value = false
  torch.value = null
}
onBeforeUnmount(stop)

async function start() {
  stop()
  const { native } = platform
  if (native) {
    error.value = ''
    try {
      const value = await native.scan()
      if (value) emit('read', value)
    } catch {
      error.value = 'Não foi possível abrir a câmera. Confira a permissão nas configurações do aparelho ou escolha uma foto do QR Code.'
    }
    return
  }
  const current = ++run
  error.value = ''
  active.value = true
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
    const decode = frameDecoder()
    while (current === run) {
      const value = await decode(video.value!).catch(() => null)
      if (value && current === run) {
        stop()
        navigator.vibrate?.(80)
        emit('read', value)
        return
      }
      await new Promise((r) => setTimeout(r, 150))
    }
  } catch (e) {
    if (current !== run) return
    stop()
    error.value =
      (e as DOMException).name === 'NotAllowedError'
        ? 'Permita o uso da câmera nas configurações do navegador ou escolha uma foto do QR Code.'
        : 'Não foi possível abrir a câmera. Escolha uma foto do QR Code.'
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

async function readImage(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  stop()
  error.value = ''
  try {
    const bitmap = await createImageBitmap(file)
    const value = await decodePhoto(bitmap)
    bitmap.close()
    if (value) emit('read', value)
    else error.value = 'Nenhum QR Code encontrado na foto. Aproxime o código e evite reflexos, ou digite a chave de acesso.'
  } catch {
    error.value = 'Não foi possível ler esta imagem.'
  }
}
</script>

<template>
  <div class="grid grid-cols-1 gap-4">
    <UiAlert v-if="error" tone="error">{{ error }}</UiAlert>
    <div v-show="active" class="relative overflow-hidden rounded-xl bg-black">
      <video ref="video" muted playsinline class="aspect-square w-full object-cover md:aspect-video" />
      <div class="pointer-events-none absolute inset-0 m-auto aspect-square h-3/5 rounded-2xl border-4 border-white/80" />
    </div>
    <p v-if="active" class="text-sm text-muted">Enquadre o QR Code impresso na nota.</p>
    <div class="flex flex-wrap gap-3">
      <UiButton v-if="!active" :busy="busy" @click="start">Abrir câmera</UiButton>
      <UiButton v-else variant="secondary" @click="stop">Fechar câmera</UiButton>
      <UiButton v-if="torch !== null" variant="secondary" :aria-pressed="torch" @click="toggleTorch">
        {{ torch ? 'Apagar lanterna' : 'Acender lanterna' }}
      </UiButton>
      <UiButton variant="secondary" :disabled="busy" @click="picker?.click()">Escolher foto do QR Code</UiButton>
      <input ref="picker" type="file" accept="image/*" class="hidden" aria-label="Foto do QR Code" @change="readImage" />
    </div>
  </div>
</template>
