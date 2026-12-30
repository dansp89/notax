<script setup lang="ts">
import { onBeforeUnmount, ref, useTemplateRef } from 'vue'
import { UiAlert, UiButton } from '@notax/ui'
import { ApiError } from '../../lib/api'
import { playFailed } from '../../lib/sounds'
import { platform } from '../../lib/platform'
import type { Reading } from './findKey'
import { loadPhoto, PHOTO_TYPES } from './loadPhoto'
import { keyFromPhoto } from './photoReader'

const props = defineProps<{ busy: boolean; service: string }>()
const emit = defineEmits<{ read: [reading: Reading] }>()
const camera = useTemplateRef('camera')
const gallery = useTemplateRef('gallery')
const reading = ref(false)
const sending = ref(false)
const error = ref('')
let gone = false
onBeforeUnmount(() => (gone = true))

async function choose(event: Event) {
  const target = event.target as HTMLInputElement
  const file = target.files?.[0]
  if (!file || reading.value || props.busy) return
  reading.value = true
  error.value = ''
  try {
    const photo = await loadPhoto(file).catch(() => null)
    if (!photo) {
      error.value = 'Não foi possível abrir esta foto. Use JPG, PNG, HEIC, AVIF ou WebP.'
      return
    }
    const found = await keyFromPhoto(photo, () => (sending.value = true)).finally(() => photo.close())
    if (gone) return
    if (found) emit('read', found)
    else error.value = 'Não foi possível ler a chave. Fotografe de perto, sem reflexos e com todos os 44 números no quadro.'
  } catch (e) {
    error.value = e instanceof ApiError ? e.message : 'O leitor de texto não abriu. Confira a conexão e tente de novo, ou digite a chave.'
  } finally {
    target.value = '' // permite escolher a mesma foto outra vez
    reading.value = sending.value = false
    if (error.value) playFailed()
    void platform.native?.forgetPhotos()
  }
}
</script>

<template>
  <div class="grid grid-cols-1 gap-3">
    <UiAlert v-if="error" tone="error">{{ error }}</UiAlert>
    <div class="actions">
      <UiButton type="button" class="not-pointer-coarse:hidden" :busy="reading" :disabled="busy" @click="camera?.click()">Tirar foto</UiButton>
      <UiButton type="button" variant="secondary" :busy="reading" :disabled="busy" @click="gallery?.click()">Escolher foto</UiButton>
    </div>
    <p class="text-sm text-muted" role="status">{{ sending ? 'O aparelho não conseguiu. Enviando a foto para leitura…' : reading ? 'Lendo a chave…' : `Enquadre os números da chave de acesso. ${service ? `Se o aparelho não conseguir ler, a foto é enviada a ${service}.` : 'A foto é lida no aparelho e não é enviada.'}` }}</p>
    <input ref="camera" type="file" accept="image/*" capture="environment" class="hidden" aria-label="Foto da chave tirada agora" @change="choose" />
    <input ref="gallery" type="file" :accept="PHOTO_TYPES" class="hidden" aria-label="Foto da chave" @change="choose" />
  </div>
</template>
