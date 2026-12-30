<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref, useTemplateRef } from 'vue'
import AppIcon, { type IconName } from './AppIcon.vue'
import IconButton from './IconButton.vue'

/** Os três pontos que guardam as ações quando não há largura para os botões. */
export interface MenuOption {
  icon: IconName
  label: string
  disabled?: boolean
  run: () => unknown
}
defineProps<{ options: MenuOption[]; label: string }>()
const root = useTemplateRef('root')
const list = useTemplateRef('list')
const open = ref(false)
const items = () => [...(list.value?.querySelectorAll<HTMLElement>('button:enabled') ?? [])]

async function show() {
  open.value = true
  await nextTick()
  items()[0]?.focus({ preventScroll: true })
}
function close() {
  open.value = false
  root.value?.querySelector('button')?.focus({ preventScroll: true })
}
function choose(option: MenuOption) {
  close()
  option.run()
}
function onKey(event: KeyboardEvent) {
  if (!open.value) return
  const all = items()
  const now = all.indexOf(document.activeElement as HTMLElement)
  if (event.key === 'Escape') close()
  else if (event.key === 'ArrowDown') all[(now + 1) % all.length]?.focus()
  else if (event.key === 'ArrowUp') all.at(now <= 0 ? -1 : now - 1)?.focus()
  else return
  event.preventDefault()
}
const outside = (event: Event) => {
  if (open.value && !root.value?.contains(event.target as Node)) open.value = false
}
onMounted(() => ['pointerdown', 'focusin'].forEach((t) => document.addEventListener(t, outside)))
onBeforeUnmount(() => ['pointerdown', 'focusin'].forEach((t) => document.removeEventListener(t, outside)))
</script>

<template>
  <div ref="root" class="relative" @keydown="onKey">
    <IconButton icon="more" :label="label" aria-haspopup="menu" :aria-expanded="open" @click="open ? close() : show()" />
    <div v-if="open" ref="list" role="menu" :aria-label="label" class="page-enter absolute top-full right-0 z-10 mt-1 w-max min-w-44 rounded-xl border border-line bg-surface p-1.5 shadow-bar">
      <button
        v-for="o in options"
        :key="o.label"
        type="button"
        role="menuitem"
        :disabled="o.disabled"
        class="flex min-h-12 w-full items-center gap-3 rounded-lg px-3 text-left font-medium hover:bg-canvas focus-visible:bg-canvas focus-visible:outline-none disabled:opacity-40"
        @click="choose(o)"
      >
        <AppIcon :name="o.icon" class="!size-5 text-brand" />{{ o.label }}
      </button>
    </div>
  </div>
</template>
