<script setup lang="ts" generic="T extends string">
import { nextTick, onMounted, useTemplateRef, watch } from 'vue'

const props = defineProps<{ tabs: { id: T; label: string }[]; label: string; sub?: boolean }>()
const active = defineModel<T>({ required: true })
const buttons = useTemplateRef('buttons')
const bar = useTemplateRef('bar')

const button = (id: T) => buttons.value?.find((b) => b.id === `aba-${id}`)
const reveal = () => button(active.value)?.scrollIntoView({ block: 'nearest', inline: 'center' })
// Quem abre pelo endereço ou por outro menu também precisa ver qual aba está ativa.
onMounted(reveal)
watch(
  active,
  () => {
    reveal()
    toStart()
  },
  { flush: 'post' },
)

/** Com a barra presa no topo, a aba escolhida começa do início, e não do meio. */
function toStart() {
  if (props.sub || !bar.value) return
  const stuck = bar.value.getBoundingClientRect().top
  bar.value.style.position = 'static'
  const place = bar.value.getBoundingClientRect().top
  bar.value.style.position = ''
  if (place < stuck) window.scrollBy({ top: place - stuck, behavior: 'instant' })
}

async function select(id: T) {
  active.value = id
  await nextTick()
  button(id)?.focus({ preventScroll: true })
}

/** Setas, Home e End trocam de aba, como o padrão de acessibilidade pede. */
function onKey(event: KeyboardEvent) {
  const last = props.tabs.length - 1
  const now = props.tabs.findIndex((t) => t.id === active.value)
  const next = { ArrowRight: now === last ? 0 : now + 1, ArrowLeft: now === 0 ? last : now - 1, Home: 0, End: last }[event.key]
  if (next === undefined) return
  event.preventDefault()
  void select(props.tabs[next]!.id)
}
</script>

<template>
  <!-- As abas da tela ficam presas logo abaixo do topo, com o mesmo fundo dele. As subabas rolam com o conteúdo. -->
  <div ref="bar" :class="!sub && 'sticky top-[calc(4rem+var(--safe-top))] z-[5] -mx-4 -my-2 bg-canvas px-4 py-2 md:-mx-8 md:px-8'">
    <div
      role="tablist"
      :aria-label="label"
      class="flex [scrollbar-width:none] overflow-x-auto"
      :class="sub ? 'gap-2' : 'gap-1 rounded-2xl bg-line/60 p-1'"
      @keydown="onKey"
    >
      <button
        v-for="t in tabs"
        :id="`aba-${t.id}`"
        :key="t.id"
        ref="buttons"
        type="button"
        role="tab"
        :aria-selected="active === t.id"
        :aria-controls="`painel-${t.id}`"
        :tabindex="active === t.id ? 0 : -1"
        class="min-h-11 rounded-xl text-sm font-semibold whitespace-nowrap transition active:scale-[.97] focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-brand"
        :class="[
          sub ? 'border px-4' : 'flex-1 px-2.5 sm:px-3',
          active !== t.id ? (sub ? 'border-line text-muted hover:text-ink' : 'text-muted hover:text-ink') : sub ? 'border-brand bg-brand/12 text-brand' : 'bg-surface text-brand shadow-card',
        ]"
        @click="select(t.id)"
      >
        {{ t.label }}
      </button>
    </div>
  </div>
</template>
