<script setup lang="ts">
import { ref, useTemplateRef } from 'vue'
import IconButton from './IconButton.vue'

/** Janela sobre a tela. Fecha no X, no Esc, no voltar do Android e ao tocar fora. */
const props = defineProps<{
  label: string
  /** Com algo preenchido, um toque fora sem querer não fecha. */
  keep?: boolean
}>()
const dialog = useTemplateRef('dialog')
const open = ref(false)
const close = () => dialog.value?.close()
defineExpose({
  show() {
    open.value = true
    dialog.value?.showModal()
  },
  close,
})
</script>

<template>
  <dialog
    ref="dialog"
    :aria-label="label"
    class="m-auto max-h-[85dvh] w-[calc(100%-2rem)] max-w-xl overflow-y-auto overscroll-contain rounded-3xl bg-canvas text-ink backdrop:bg-black/45"
    @close="open = false"
    @click.self="!props.keep && close()"
  >
    <div v-if="open" class="grid grid-cols-1 gap-4 p-4">
      <header class="flex items-start gap-2 pl-1">
        <div class="min-w-0 flex-1 pt-2">
          <slot name="title"><h2 class="text-lg leading-tight font-bold">{{ label }}</h2></slot>
        </div>
        <IconButton icon="close" label="Fechar" @click="close" />
      </header>
      <slot />
    </div>
  </dialog>
</template>
