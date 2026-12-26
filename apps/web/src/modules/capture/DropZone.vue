<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, useTemplateRef } from 'vue'
import AppIcon from '../../components/AppIcon.vue'

const props = defineProps<{ label: string; title: string; hint: string; accept: string; busy: boolean; busyText: string }>()
const emit = defineEmits<{ files: [files: File[]] }>()
const input = useTemplateRef('input')
const over = ref(false)

function send(list: Iterable<File> | null | undefined) {
  const files = [...(list ?? [])]
  if (files.length && !props.busy) emit('files', files)
}
function choose(event: Event) {
  const target = event.target as HTMLInputElement
  const files = [...(target.files ?? [])]
  target.value = '' // permite escolher o mesmo arquivo outra vez
  send(files)
}

// A página inteira aceita o arquivo: errar o quadro não pode fazer o navegador abri-lo.
const hasFiles = (e: DragEvent) => !!e.dataTransfer?.types.includes('Files')
function drag(e: DragEvent) {
  if (!hasFiles(e)) return
  e.preventDefault()
  e.dataTransfer!.dropEffect = props.busy ? 'none' : 'copy'
  over.value = !props.busy
}
function leave(e: DragEvent) {
  if (!e.relatedTarget) over.value = false
}
function drop(e: DragEvent) {
  if (!hasFiles(e)) return
  e.preventDefault()
  over.value = false
  send(e.dataTransfer?.files)
}
function paste(e: ClipboardEvent) {
  if (!e.clipboardData?.files.length) return
  e.preventDefault()
  send(e.clipboardData.files)
}
const listeners = { dragenter: drag, dragover: drag, dragleave: leave, drop, paste } as Record<string, (e: never) => void>
onMounted(() => Object.entries(listeners).forEach(([name, f]) => window.addEventListener(name, f as EventListener)))
onBeforeUnmount(() => Object.entries(listeners).forEach(([name, f]) => window.removeEventListener(name, f as EventListener)))
</script>

<template>
  <div>
    <button
      type="button"
      :disabled="busy"
      :aria-busy="busy"
      class="grid min-h-44 w-full cursor-pointer place-items-center content-center gap-2 rounded-2xl border-2 border-dashed p-6 text-center transition focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand disabled:cursor-progress"
      :class="over ? 'scale-[1.01] border-brand bg-brand/12' : 'border-line hover:border-brand hover:bg-brand/5'"
      @click="input?.click()"
    >
      <span class="grid size-12 place-items-center rounded-full bg-brand/12 text-brand"><AppIcon name="upload" /></span>
      <span class="font-semibold" role="status">{{ busy ? busyText : over ? 'Solte para enviar' : title }}</span>
      <span class="hidden text-sm text-muted pointer-fine:inline">Arraste para cá, cole com Ctrl+V ou clique para escolher.</span>
      <span class="text-sm text-muted">{{ hint }}</span>
    </button>
    <input ref="input" type="file" :accept="accept" multiple class="hidden" :aria-label="label" @change="choose" />
  </div>
</template>
