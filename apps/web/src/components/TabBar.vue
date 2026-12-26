<script setup lang="ts" generic="T extends string">
import { nextTick, useTemplateRef } from 'vue'

const props = defineProps<{ tabs: { id: T; label: string }[]; label: string }>()
const active = defineModel<T>({ required: true })
const buttons = useTemplateRef('buttons')

async function select(id: T) {
  active.value = id
  await nextTick()
  const button = buttons.value?.find((b) => b.id === `aba-${id}`)
  button?.focus({ preventScroll: true })
  button?.scrollIntoView({ block: 'nearest', inline: 'center' })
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
  <div role="tablist" :aria-label="label" class="flex [scrollbar-width:none] gap-1 overflow-x-auto rounded-2xl bg-line/60 p-1" @keydown="onKey">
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
      class="min-h-11 flex-1 rounded-xl px-1.5 text-sm font-semibold whitespace-nowrap sm:px-3 transition active:scale-[.97] focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-brand"
      :class="active === t.id ? 'bg-surface text-brand shadow-card' : 'text-muted hover:text-ink'"
      @click="select(t.id)"
    >
      {{ t.label }}
    </button>
  </div>
</template>
