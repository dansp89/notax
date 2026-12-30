<script setup lang="ts">
import type { PDFDocumentLoadingTask, PDFPageProxy } from 'pdfjs-dist'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, useTemplateRef } from 'vue'
import { UiAlert } from '@notax/ui'
import IconButton from '../../components/IconButton.vue'
import LoadingShimmer from '../../components/LoadingShimmer.vue'
import { openPdf } from './openPdf'
import { panZoom } from './panZoom'

/** Mostra o PDF folha por folha, para o aparelho que não tem um leitor próprio. */
const props = defineProps<{ file: Blob }>()

const MAX = 5
const STEP = 1.5
const PIXELS = 12_000_000 // acima disso, celulares simples ficam sem memória
const pages = shallowRef<PDFPageProxy[]>([])
const failed = ref(false)
const zoom = ref(1) // 1: a folha ocupa a largura da área
const smallest = ref(1)
const turn = ref(0)
const current = ref(1)
const full = ref(false)
const box = useTemplateRef('box')
const stage = useTemplateRef('stage')
const dialog = useTemplateRef('dialog')
const visible = new Set<number>()
const drawn = new Map<number, string>()
let task: PDFDocumentLoadingTask | undefined
let view: ReturnType<typeof panZoom> | undefined
let observer: IntersectionObserver | undefined
let closed = false

const ratios = computed(() =>
  pages.value.map((page) => {
    const { width, height } = page.getViewport({ scale: 1, rotation: page.rotate + turn.value })
    return width / height
  }),
)

onMounted(async () => {
  try {
    task = await openPdf(props.file)
    if (closed) return void task.destroy()
    const pdf = await task.promise
    const list: PDFPageProxy[] = []
    for (let n = 1; n <= pdf.numPages; n++) list.push(await pdf.getPage(n))
    if (closed) return
    pages.value = list
    await nextTick()
    if (!box.value || !stage.value) return
    view = panZoom(box.value, stage.value, { max: MAX, min, chain: () => !full.value, moved, settled: redraw })
    observer = new IntersectionObserver(watchSheets, { root: box.value, rootMargin: '400px' })
    for (const holder of holders()) observer.observe(holder)
  } catch {
    failed.value = !closed
  }
})
onBeforeUnmount(() => {
  closed = true
  observer?.disconnect()
  view?.stop()
  void task?.destroy()
})

/** Em tela cheia dá para afastar até ver a folha inteira. */
function min() {
  const area = box.value
  smallest.value = full.value && area ? Math.min(1, (area.clientHeight / area.clientWidth) * Math.min(...ratios.value)) : 1
  return smallest.value
}
const holders = () => [...(stage.value?.children ?? [])] as HTMLElement[]
function moved(value: number) {
  zoom.value = value
  if (pages.value.length < 2 || !box.value) return
  const area = box.value.getBoundingClientRect()
  const index = holders().findIndex((h) => h.getBoundingClientRect().bottom > area.top + area.height / 2)
  current.value = index < 0 ? pages.value.length : index + 1
}

/** Só as folhas perto da tela ficam desenhadas. */
function watchSheets(entries: IntersectionObserverEntry[]) {
  for (const { target, isIntersecting } of entries) {
    const n = Number((target as HTMLElement).dataset.sheet)
    if (isIntersecting) {
      visible.add(n)
      void draw(n)
    } else {
      visible.delete(n)
      drawn.delete(n)
      target.replaceChildren()
    }
  }
}
const redraw = () => visible.forEach((n) => void draw(n))
async function draw(n: number) {
  const page = pages.value[n]
  const holder = holders()[n]
  if (!page || !holder?.clientWidth) return
  const rotation = page.rotate + turn.value
  const width = Math.round(Math.min(holder.clientWidth * devicePixelRatio, Math.sqrt(PIXELS * ratios.value[n]!)))
  const version = `${width}/${rotation}`
  if (drawn.get(n) === version) return
  drawn.set(n, version)
  const canvas = document.createElement('canvas')
  const viewport = page.getViewport({ scale: width / page.getViewport({ scale: 1, rotation }).width, rotation })
  canvas.width = Math.floor(viewport.width)
  canvas.height = Math.floor(viewport.height)
  canvas.className = 'block size-full'
  try {
    await page.render({ canvas, viewport }).promise
    // A folha anterior fica à vista até a nova estar pronta.
    if (!closed && drawn.get(n) === version) holder.replaceChildren(canvas)
  } catch {
    if (drawn.get(n) === version) drawn.delete(n)
    failed.value = !closed && !holder.firstChild
  }
}

async function rotate() {
  turn.value = (turn.value + 90) % 360
  for (const holder of holders()) holder.replaceChildren() // deitada na moldura em pé, sairia esticada
  await nextTick()
  view?.refresh()
  redraw()
}
async function expand() {
  full.value = true
  await nextTick()
  dialog.value?.showModal() // o botão voltar do Android fecha a janela aberta
}
</script>

<template>
  <UiAlert v-if="failed" tone="error">Não foi possível mostrar o PDF aqui. Toque em Baixar para abrir em outro aplicativo.</UiAlert>
  <LoadingShimmer v-else-if="!pages.length" kind="sheet" label="Abrindo o PDF" />
  <div v-else>
    <dialog ref="dialog" aria-label="PDF em tela cheia" class="m-0 h-dvh max-h-none w-screen max-w-none bg-canvas pt-(--safe-top) pb-(--safe-bottom) text-ink" @close="full = false" />
    <Teleport :to="dialog" :disabled="!full">
      <div class="flex flex-col gap-2" :class="full && 'h-full'">
        <div class="flex items-center" :class="full && 'px-2 pt-1'" role="group" aria-label="Ver o PDF">
          <span v-if="pages.length > 1" class="mr-auto px-1 text-sm text-muted tabular-nums" role="status" :aria-label="`Folha ${current} de ${pages.length}`">{{ current }}/{{ pages.length }}</span>
          <IconButton icon="minus" label="Diminuir" class="ml-auto" :disabled="zoom <= smallest + 0.001" @click="view?.zoomBy(1 / STEP)" />
          <button type="button" class="min-h-11 min-w-12 rounded-full text-center text-sm tabular-nums hover:bg-line/50 focus-visible:outline-2 focus-visible:outline-brand" title="Ajustar à largura" :aria-label="`${Math.round(zoom * 100)}%. Ajustar à largura`" @click="view?.zoomTo(1)">{{ Math.round(zoom * 100) }}%</button>
          <IconButton icon="plus" label="Aumentar" :disabled="zoom >= MAX - 0.001" @click="view?.zoomBy(STEP)" />
          <IconButton icon="rotate" label="Girar" @click="rotate" />
          <IconButton v-if="full" icon="close" label="Sair da tela cheia" @click="dialog?.close()" />
          <IconButton v-else icon="expand" label="Tela cheia" @click="expand" />
        </div>
        <div
          ref="box"
          tabindex="0"
          role="group"
          aria-label="PDF da nota"
          class="cursor-grab touch-none overflow-hidden bg-line/60 select-none focus-visible:outline-2 focus-visible:outline-brand active:cursor-grabbing"
          :class="full ? 'min-h-0 flex-1' : 'max-h-[calc(100dvh-14rem)] min-h-80 rounded-xl border border-line'"
        >
          <!-- Os espaços são em % para crescerem junto com as folhas. -->
          <div ref="stage" class="origin-top-left">
            <div v-for="(ratio, i) in ratios" :key="i" :data-sheet="i" role="img" :aria-label="`Folha ${i + 1} de ${pages.length}`" class="pointer-events-none bg-white not-first:mt-[2%]" :style="{ aspectRatio: ratio }" />
          </div>
        </div>
      </div>
    </Teleport>
  </div>
</template>
