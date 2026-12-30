<script setup lang="ts">
import { onBeforeUnmount, ref, useTemplateRef } from 'vue'
import { UiAlert, UiButton } from '@notax/ui'
import { platform } from '../../lib/platform'
import { loadPhoto, PHOTO_TYPES } from './loadPhoto'
import { readKey } from './readKey'

const props = defineProps<{ busy: boolean }>()
const emit = defineEmits<{ read: [key: string] }>()
const camera = useTemplateRef('camera')
const gallery = useTemplateRef('gallery')
const reading = ref(false)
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
    const key = await readKey(photo).finally(() => photo.close())
    if (gone) return
    if (key) emit('read', key)
    else error.value = 'Não foi possível ler a chave. Fotografe de perto, sem reflexos e com todos os 44 números no quadro.'
  } catch {
    error.value = 'O leitor de texto não abriu. Confira a conexão e tente de novo, ou digite a chave.'
  } finally {
    target.value = '' // permite escolher a mesma foto outra vez
    reading.value = false
    void platform.native?.forgetPhotos()
  }
}
</script>

<template>
  <div class="grid grid-cols-1 gap-3">
    <UiAlert v-if="error" tone="error">{{ error }}</UiAlert>
    <div class="flex gap-2 *:flex-1 *:px-2 *:whitespace-nowrap sm:*:flex-none sm:*:px-5">
      <UiButton type="button" class="not-pointer-coarse:hidden" :busy="reading" :disabled="busy" @click="camera?.click()">Tirar foto</UiButton>
      <UiButton type="button" variant="secondary" :busy="reading" :disabled="busy" @click="gallery?.click()">Escolher foto</UiButton>
    </div>
    <p class="text-sm text-muted" role="status">{{ reading ? 'Lendo a chave…' : 'Enquadre os números da chave de acesso. A foto é lida no aparelho e não é enviada.' }}</p>
    <input ref="camera" type="file" accept="image/*" capture="environment" class="hidden" aria-label="Foto da chave tirada agora" @change="choose" />
    <input ref="gallery" type="file" :accept="PHOTO_TYPES" class="hidden" aria-label="Foto da chave" @change="choose" />
  </div>
</template>
