<script setup lang="ts">
import { ref, useTemplateRef } from 'vue'
import { UiAlert, UiButton } from '@notax/ui'
import { confirmAction } from '../lib/dialog'
import { squarePhoto } from '../lib/squarePhoto'
import { useAction } from '../lib/useAction'
import { PHOTO_TYPES } from '../modules/capture/loadPhoto'

/** Escolhe, prepara e envia uma imagem. A prévia vem no slot. */
const props = defineProps<{
  label: string
  noun: string
  fit: 'cover' | 'contain'
  present: boolean
  upload: (image: Blob) => Promise<void>
  remove: () => Promise<void>
  /** Outra origem para a imagem, que não um arquivo. */
  other?: { label: string; hint: string; use: () => Promise<void> }
}>()
const input = useTemplateRef('input')
const unreadable = ref(false)
const { state, run } = useAction()

function choose(event: Event) {
  const target = event.target as HTMLInputElement
  const file = target.files?.[0]
  target.value = '' // permite escolher o mesmo arquivo outra vez
  if (!file) return
  return run(async () => {
    unreadable.value = false
    let image: Blob
    try {
      image = await squarePhoto(file, props.fit)
    } catch {
      unreadable.value = true
      return
    }
    await props.upload(image)
  })
}
const useOther = () =>
  run(async () => {
    unreadable.value = false
    await props.other!.use()
  })
const discard = () => {
  unreadable.value = false
  return confirmAction({ title: `Remover ${props.noun}?`, text: 'Para voltar a usar, será preciso escolher a imagem de novo.', confirm: 'Remover', danger: true }, props.remove)
}
</script>

<template>
  <div>
    <div class="flex items-center gap-4">
      <slot />
      <!-- No celular, um botão sobre o outro ao lado da imagem. -->
      <div class="grid min-w-0 flex-1 gap-2 sm:flex sm:flex-wrap">
        <UiButton variant="secondary" :busy="state.busy" @click="input?.click()">
          {{ state.busy ? 'Salvando…' : `${present ? 'Trocar' : 'Escolher'} ${noun}` }}
        </UiButton>
        <UiButton v-if="other" variant="secondary" :disabled="state.busy" @click="useOther">{{ other.label }}</UiButton>
        <UiButton v-if="present" variant="danger" :disabled="state.busy" @click="discard">Remover</UiButton>
      </div>
      <input ref="input" type="file" :accept="PHOTO_TYPES" class="hidden" :aria-label="label" @change="choose" />
    </div>
    <p v-if="other" class="mt-3 text-sm text-muted">{{ other.hint }}</p>
    <UiAlert v-if="state.error || unreadable" tone="error" class="mt-4">
      {{ state.error || 'Não conseguimos abrir este arquivo. Tente outro, em JPG, PNG, HEIC, AVIF ou WebP.' }}
    </UiAlert>
  </div>
</template>
